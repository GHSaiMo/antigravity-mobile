import Darwin
import Foundation
import Network
import os
import Security

extension Notification.Name {
    public nonisolated static let deviceTokenRevoked = Notification.Name("antigravity.device_token_revoked")
}

/// Strictly origin-scoped Cloudflare Access Service Token (`CF-Access-Client-Id` / `CF-Access-Client-Secret`)
/// helper for self-hosted custom HTTPS reverse proxies and Cloudflare Tunnels.
/// Guarantees headers are ONLY attached to the exact configured non-LAN, non-official `https://` origin
/// and NEVER leaked on cross-origin redirects, LAN/Tailscale fallbacks, official relay hops, or inner E2EE frames.
public nonisolated enum CloudflareAccessAuth {
    public static let clientIdHeader = "CF-Access-Client-Id"
    public static let clientSecretHeader = "CF-Access-Client-Secret"
    public static let errorCode = "cf_access_rejected"

    public struct Credentials: Equatable, Sendable {
        public let clientId: String
        public let clientSecret: String

        public init(clientId: String, clientSecret: String) {
            self.clientId = clientId
            self.clientSecret = clientSecret
        }
    }

    public static func sanitizeHeaderValue(_ raw: String?) -> String? {
        guard let raw else { return nil }
        let stripped = String(raw.unicodeScalars.filter { scalar in
            scalar.value >= 0x20 && scalar.value != 0x7F
        }).trimmingCharacters(in: .whitespacesAndNewlines)
        return stripped.isEmpty ? nil : stripped
    }

    /// Normalizes an `https://` or `wss://` URL to `"https://<host>:<port>"` ONLY when it is
    /// an eligible user-controlled public custom HTTPS origin (excluding LAN, Tailscale,
    /// `trycloudflare.com` quick tunnels, and official Multigravity managed relays).
    public static func normalizedCustomOrigin(url: URL?) -> String? {
        guard let url,
              url.user == nil,
              url.password == nil,
              let scheme = url.scheme?.lowercased(),
              (scheme == "https" || scheme == "wss"),
              let rawHost = url.host else {
            return nil
        }
        let host = rawHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        guard !host.isEmpty,
              !NetworkTransport.isLocalOrPrivateHost(host),
              !NetworkTransport.isOfficialOrQuickTunnelHost(host) else {
            return nil
        }
        let port = url.port ?? 443
        return "https://\(host):\(port)"
    }

    public static func normalizedCustomOrigin(from raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        guard let url = URL(string: trimmed) else { return nil }
        return normalizedCustomOrigin(url: url)
    }

    /// Human-readable origin label (`https://host` or `https://host:port`) for UI scoping hints.
    public static func displayOrigin(from raw: String?) -> String? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty,
              let url = URL(string: trimmed),
              normalizedCustomOrigin(url: url) != nil,
              let rawHost = url.host else {
            return nil
        }
        let host = rawHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        let port = url.port ?? 443
        return port == 443 ? "https://\(host)" : "https://\(host):\(port)"
    }

    public static func isEligibleCustomOrigin(from raw: String?) -> Bool {
        normalizedCustomOrigin(from: raw) != nil
    }

    public static func eligibleCustomOrigin(for profile: GatewayProfile) -> String? {
        if let custom = normalizedCustomOrigin(from: profile.customServerURL) {
            return custom
        }
        if let primary = normalizedCustomOrigin(from: profile.primaryCloudURL) {
            return primary
        }
        return nil
    }

    public static func activeProfileOriginAndCredentials() -> (origin: String, credentials: Credentials)? {
        let origin: String?
        if let active = GatewayRuntimeState.shared.activeProfileSnapshot() {
            origin = eligibleCustomOrigin(for: active)
        } else {
            let defaults = UserDefaults.standard
            origin = normalizedCustomOrigin(from: defaults.string(forKey: "antigravity.custom_server_url"))
                ?? normalizedCustomOrigin(from: defaults.string(forKey: "antigravity.primary_cloud_url"))
        }
        guard let origin,
              let clientId = sanitizeHeaderValue(KeychainHelper.shared.read(key: .cfAccessClientId)),
              let clientSecret = sanitizeHeaderValue(KeychainHelper.shared.read(key: .cfAccessClientSecret)) else {
            return nil
        }
        return (origin, Credentials(clientId: clientId, clientSecret: clientSecret))
    }

    public static func stripHeaders(from request: inout URLRequest) {
        request.setValue(nil, forHTTPHeaderField: clientIdHeader)
        request.setValue(nil, forHTTPHeaderField: clientSecretHeader)
    }

    public static func hasCredentialsHeader(in request: URLRequest) -> Bool {
        if let id = request.value(forHTTPHeaderField: clientIdHeader), !id.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return true
        }
        if let secret = request.value(forHTTPHeaderField: clientSecretHeader), !secret.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return true
        }
        return false
    }

    /// Applies CF Access Service Token headers to `request` strictly when `request.url` matches
    /// `origin` (exact scheme/host/port). Otherwise leaves headers absent (or strips stale ones).
    public static func applyHeaders(
        to request: inout URLRequest,
        origin: String?,
        clientId: String?,
        clientSecret: String?
    ) {
        guard let targetOrigin = normalizedCustomOrigin(url: request.url),
              let allowedOrigin = origin,
              targetOrigin == allowedOrigin,
              let cleanId = sanitizeHeaderValue(clientId),
              let cleanSecret = sanitizeHeaderValue(clientSecret) else {
            stripHeaders(from: &request)
            return
        }
        request.setValue(cleanId, forHTTPHeaderField: clientIdHeader)
        request.setValue(cleanSecret, forHTTPHeaderField: clientSecretHeader)
    }

    /// Applies per-profile CF Access Service Token headers for either an explicit `GatewayRequestContext`
    /// or the currently active gateway profile. Preserves already-attached ephemeral pairing headers
    /// ONLY if the target URL is an eligible public custom HTTPS origin.
    public static func applyHeaders(to request: inout URLRequest, context: GatewayRequestContext? = nil) {
        if let context {
            applyHeaders(
                to: &request,
                origin: context.cfAccessOrigin,
                clientId: context.cfAccessClientId,
                clientSecret: context.cfAccessClientSecret
            )
            return
        }
        // Preserve explicit per-request headers (e.g. during manual pairing before a profile exists)
        // strictly if the destination is an eligible public custom HTTPS origin.
        if let existingId = sanitizeHeaderValue(request.value(forHTTPHeaderField: clientIdHeader)),
           let existingSecret = sanitizeHeaderValue(request.value(forHTTPHeaderField: clientSecretHeader)) {
            if normalizedCustomOrigin(url: request.url) != nil {
                request.setValue(existingId, forHTTPHeaderField: clientIdHeader)
                request.setValue(existingSecret, forHTTPHeaderField: clientSecretHeader)
                return
            }
            stripHeaders(from: &request)
            return
        }
        guard let active = activeProfileOriginAndCredentials() else {
            stripHeaders(from: &request)
            return
        }
        applyHeaders(
            to: &request,
            origin: active.origin,
            clientId: active.credentials.clientId,
            clientSecret: active.credentials.clientSecret
        )
    }

    public static func isCloudflareAccessRedirectLocation(_ location: String?) -> Bool {
        guard let raw = location?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return false
        }
        let lower = raw.lowercased()
        if lower.contains("/cdn-cgi/access/login") || lower.contains("/cdn-cgi/access/") {
            return true
        }
        if let url = URL(string: raw),
           let host = url.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased() {
            if host == "cloudflareaccess.com" || host.hasSuffix(".cloudflareaccess.com") {
                return true
            }
        }
        return false
    }

    private static func headerValue(_ headers: [AnyHashable: Any], named name: String) -> String? {
        headers.first { key, _ in
            String(describing: key).caseInsensitiveCompare(name) == .orderedSame
        }.map { String(describing: $0.value).trimmingCharacters(in: .whitespacesAndNewlines) }
    }

    private static func hasHeaderPrefix(_ headers: [AnyHashable: Any], prefix: String) -> Bool {
        let lowerPrefix = prefix.lowercased()
        return headers.keys.contains { key in
            String(describing: key).lowercased().hasPrefix(lowerPrefix)
        }
    }

    /// True when `data` looks like a genuine MGY JSON error response (`{"error":...}` or `{"code":...}`).
    public static func isMgyJSONErrorBody(_ data: Data?) -> Bool {
        guard let data, !data.isEmpty,
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            return false
        }
        if let err = obj["error"] as? String, !err.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return true
        }
        if let code = obj["code"] as? String, !code.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return true
        }
        return false
    }

    public static func isCloudflareAccessRejectionBody(_ data: Data?) -> Bool {
        guard let data, !data.isEmpty else { return false }
        if isMgyJSONErrorBody(data) {
            return false
        }
        let snippet = String(data: data.prefix(2048), encoding: .utf8)?.lowercased() ?? ""
        if snippet.isEmpty { return false }
        if snippet.contains("cloudflareaccess.com")
            || snippet.contains("/cdn-cgi/access/")
            || snippet.contains("cloudflare access")
            || snippet.contains("access.denied")
            || snippet.contains("cf-access") {
            return true
        }
        if (snippet.contains("<!doctype html") || snippet.contains("<html"))
            && (snippet.contains("cloudflare") || snippet.contains("forbidden") || snippet.contains("access denied") || snippet.contains("sign in")) {
            return true
        }
        return false
    }

    /// Distinguishes Cloudflare Access edge rejections (302 login redirect, 403/401 HTML/edge block)
    /// from genuine MGY gateway 401/403 JSON responses so MGY device tokens are NEVER revoked on CF Access errors.
    public static func isCloudflareAccessRejection(response: HTTPURLResponse, data: Data?) -> Bool {
        let headers = response.allHeaderFields
        if let mgyErr = headerValue(headers, named: "X-Mgy-Error"), !mgyErr.isEmpty {
            return mgyErr.lowercased() == errorCode
        }
        let status = response.statusCode
        if (300...399).contains(status) {
            if isCloudflareAccessRedirectLocation(headerValue(headers, named: "Location")) {
                return true
            }
        }
        if status == 401 || status == 403 {
            if isMgyJSONErrorBody(data) {
                return false
            }
            if isCloudflareAccessRedirectLocation(headerValue(headers, named: "Location")) {
                return true
            }
            if isCloudflareAccessRejectionBody(data) {
                return true
            }
            let contentType = headerValue(headers, named: "Content-Type")?.lowercased() ?? ""
            let isHTML = contentType.contains("text/html")
            let isJSON = contentType.contains("application/json")
            let hasCFAccessHeader = hasHeaderPrefix(headers, prefix: "cf-access-")
            let isCloudflareServer = (headerValue(headers, named: "Server")?.lowercased().contains("cloudflare") == true)
                || (headerValue(headers, named: "CF-Ray")?.isEmpty == false)
            if hasCFAccessHeader && !isJSON {
                return true
            }
            if isHTML && isCloudflareServer {
                return true
            }
            // WebSocket upgrade failure without body: 403 with HTML content-type from Cloudflare edge.
            if data == nil && status == 403 && isHTML {
                return true
            }
        }
        return false
    }
}

public enum NetworkTransportError: Error, LocalizedError, Sendable {
    case requestAlreadyDispatched(any Error)
    
    public var errorDescription: String? {
        switch self {
        case .requestAlreadyDispatched(let err):
            return String(localized: "指令已成功送达服务器，但等待响应超时 (\(err.localizedDescription))")
        }
    }
}

public nonisolated final class NetworkTransport: Sendable {
    public static let shared = NetworkTransport()
    
    private enum AnycastDispatchError: Error {
        case failedAfterDispatch(any Error)
    }

    /// Routes requests with an explicit timeout > 15s (e.g. 20s/25s/30s/90s/120s) to
    /// `extendedTimeoutSession` so `fallbackSession`'s 15s `timeoutIntervalForRequest` cap
    /// never truncates them, while preserving `fallbackSession`'s 15s default for callers
    /// that leave `URLRequest.timeoutInterval` at Foundation's unset default of 60s.
    internal static func shouldUseExtendedTimeoutSession(timeoutInterval: TimeInterval) -> Bool {
        timeoutInterval > 15 && timeoutInterval != 60
    }

    private let redirectGuardDelegate = TransportRedirectGuardDelegate()
    private let fallbackSession: URLSession
    private let extendedTimeoutSession: URLSession
    private let sharedDownloadSession: SharedFileDownloadSession
    
    public var isCellular: Bool {
        NetworkStatus.shared.isCellular
    }
    
    public var isWifi: Bool {
        NetworkStatus.shared.isWifi
    }

    public var isVpnActive: Bool {
        NetworkStatus.shared.isVpnActive
    }
    
    public init() {
        let config = URLSessionConfiguration.default
        config.timeoutIntervalForRequest = 15
        config.timeoutIntervalForResource = 180
        config.httpShouldSetCookies = false
        config.httpCookieAcceptPolicy = .never
        config.httpCookieStorage = nil
        config.protocolClasses = [DemoURLProtocol.self] + (config.protocolClasses ?? [])
        self.fallbackSession = URLSession(configuration: config, delegate: redirectGuardDelegate, delegateQueue: nil)

        let longConfig = URLSessionConfiguration.default
        longConfig.timeoutIntervalForRequest = 190
        longConfig.timeoutIntervalForResource = 300
        longConfig.httpShouldSetCookies = false
        longConfig.httpCookieAcceptPolicy = .never
        longConfig.httpCookieStorage = nil
        longConfig.protocolClasses = [DemoURLProtocol.self] + (longConfig.protocolClasses ?? [])
        self.extendedTimeoutSession = URLSession(configuration: longConfig, delegate: redirectGuardDelegate, delegateQueue: nil)
        self.sharedDownloadSession = SharedFileDownloadSession()
    }

    nonisolated internal static func isSameOrigin(_ a: URL?, _ b: URL?) -> Bool {
        guard let a, let b,
              let sA = a.scheme?.lowercased(), let sB = b.scheme?.lowercased(), sA == sB,
              let hA = a.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased(),
              let hB = b.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased(),
              !hA.isEmpty, hA == hB else {
            return false
        }
        let defaultPort = (sA == "https" || sA == "wss") ? 443 : 80
        return (a.port ?? defaultPort) == (b.port ?? defaultPort)
    }

    /// Guards URLSession HTTP redirects against HTTPS->HTTP downgrades, public->LAN SSRF,
    /// inactive profile leaks, and cross-origin redirects on authenticated/gateway/relay requests.
    nonisolated internal static func validateRedirect(
        originalRequest: URLRequest?,
        currentResponse: HTTPURLResponse,
        newRequest: URLRequest
    ) -> URLRequest? {
        guard let targetURL = newRequest.url,
              let targetScheme = targetURL.scheme?.lowercased(),
              (targetScheme == "http" || targetScheme == "https"),
              targetURL.user == nil,
              targetURL.password == nil,
              let rawTargetHost = targetURL.host else {
            return nil
        }
        let targetHost = rawTargetHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        guard !targetHost.isEmpty else {
            return nil
        }
        if targetScheme == "http" && !Self.isLocalOrPrivateHost(targetHost) {
            return nil
        }

        let origURL = originalRequest?.url ?? currentResponse.url
        let sourceURL = currentResponse.url ?? origURL
        if sourceURL?.scheme?.lowercased() == "https" && targetScheme != "https" {
            return nil
        }
        if let rawSrcHost = sourceURL?.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased(),
           !rawSrcHost.isEmpty,
           !Self.isLocalOrPrivateHost(rawSrcHost),
           Self.isLocalOrPrivateHost(targetHost) {
            return nil
        }
        if GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(targetURL) {
            return nil
        }

        let origHasCreds = originalRequest.map {
            Self.hasAuthCredentials($0) || !($0.value(forHTTPHeaderField: E2EECrypto.deviceHeader) ?? "").isEmpty
        } ?? false
        let origPath = origURL?.path.lowercased() ?? ""
        let origIsSensitive = origHasCreds
            || Self.isConfiguredGatewayOrigin(origURL)
            || origURL?.host.map({ E2EECrypto.shared.isRelayHost($0) }) == true
            || origPath.hasPrefix("/api/v1/e2ee/")
            || origPath.hasPrefix("/api/v1/auth/pair")

        if origIsSensitive {
            guard Self.isSameOrigin(origURL, targetURL) else {
                return nil
            }
            return newRequest
        }

        var sanitized = newRequest
        sanitized.setValue(nil, forHTTPHeaderField: "Authorization")
        sanitized.setValue(nil, forHTTPHeaderField: "X-Antigravity-Token")
        sanitized.setValue(nil, forHTTPHeaderField: E2EECrypto.deviceHeader)
        sanitized.setValue(nil, forHTTPHeaderField: CloudflareAccessAuth.clientIdHeader)
        sanitized.setValue(nil, forHTTPHeaderField: CloudflareAccessAuth.clientSecretHeader)
        sanitized.setValue(nil, forHTTPHeaderField: "Cookie")
        return sanitized
    }
    
    nonisolated private static func isExcludedEndpointHealPath(_ path: String) -> Bool {
        let normalized = path.lowercased()
        return normalized == "/healthz"
            || normalized == "/readyz"
            || normalized == "/api/v1/auth/pair"
            || normalized.hasPrefix("/api/v1/auth/pair/")
            || normalized == "/api/v1/e2ee/pair"
            || normalized.hasPrefix("/api/v1/e2ee/pair/")
    }

    nonisolated private static func isUnauthenticatedProbePath(_ path: String) -> Bool {
        let normalized = path.lowercased()
        return normalized == "/healthz" || normalized == "/readyz"
    }

    nonisolated private static func hasAuthCredentials(_ request: URLRequest) -> Bool {
        if let auth = request.value(forHTTPHeaderField: "Authorization")?.trimmingCharacters(in: .whitespacesAndNewlines),
           auth.lowercased().hasPrefix("bearer "),
           !auth.dropFirst(7).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return true
        }
        if let token = request.value(forHTTPHeaderField: "X-Antigravity-Token")?.trimmingCharacters(in: .whitespacesAndNewlines),
           !token.isEmpty {
            return true
        }
        if CloudflareAccessAuth.hasCredentialsHeader(in: request) {
            return true
        }
        return false
    }

    /// Decorates HTTPURLResponse with X-Antigravity-Interface header to indicate actual interface used
    private func decorateResponse(
        _ response: URLResponse,
        url: URL?,
        data: Data? = nil,
        forcedCellular: Bool = false,
        trustedByE2EE: Bool = false,
        authenticatedRequest: Bool = false,
        fromOuterE2EELayer: Bool = false,
        requestEpoch: UInt64? = nil
    ) -> URLResponse {
        guard let http = response as? HTTPURLResponse, let targetURL = url ?? http.url else {
            return response
        }
        let responseOriginMatches: Bool = {
            guard let respURL = http.url else { return true }
            return Self.isSameOrigin(respURL, targetURL)
        }()
        let expectedEpoch = requestEpoch ?? GatewayRuntimeState.shared.epoch
        let epochMatches = (GatewayRuntimeState.shared.epoch == expectedEpoch)
        let isStaleInactiveOrigin = GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(targetURL)
        let isExcludedHealPath = Self.isExcludedEndpointHealPath(targetURL.path)
        let isPairingPath = targetURL.path == "/api/v1/auth/pair" || targetURL.path == "/api/v1/e2ee/pair"
        let isSuccessStatus = (200...299).contains(http.statusCode)
        let targetHost = targetURL.host ?? ""
        let isUntrustedRelayResponse = !trustedByE2EE && (fromOuterE2EELayer || E2EECrypto.shared.isRelayHost(targetHost))
        if responseOriginMatches && epochMatches && !isStaleInactiveOrigin && !isPairingPath && (!fromOuterE2EELayer || isSuccessStatus) {
            E2EECrypto.shared.observeServerCapabilities(from: http, url: targetURL)
        }
        let canAcceptAdvertisedEndpoints = responseOriginMatches
            && epochMatches
            && !isStaleInactiveOrigin
            && !isExcludedHealPath
            && isSuccessStatus
            && (trustedByE2EE || authenticatedRequest)
            && !isUntrustedRelayResponse
            && (trustedByE2EE || Self.isConfiguredOrLocalGatewayHost(targetHost))

        // Self-heal primary Cloud URL only when advertised by an authenticated 2xx response from the active gateway
        // (never from outer cleartext headers of an E2EE/relay host, never from health/pairing endpoints,
        // and never across inactive gateway profiles or epoch transitions).
        if canAcceptAdvertisedEndpoints,
           let rawCloudHeader = http.value(forHTTPHeaderField: "X-Antigravity-Cloud-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
           !rawCloudHeader.isEmpty {
            let cloudHeader = rawCloudHeader.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            if !cloudHeader.isEmpty,
               !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(URL(string: cloudHeader)),
               Self.isValidAdvertisedCloudURL(cloudHeader, trustedByE2EE: trustedByE2EE) {
                if let host = URL(string: cloudHeader)?.host, host.lowercased().hasPrefix("r-") {
                    E2EECrypto.shared.markHostRequiresE2EE(host)
                }
                Task { @MainActor in
                    guard GatewayRuntimeState.shared.epoch == expectedEpoch else { return }
                    guard !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(targetURL),
                          !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(URL(string: cloudHeader)) else {
                        return
                    }
                    AppSettings.shared.applyAdvertisedCloudURL(
                        cloudHeader,
                        syncWidget: true,
                        trustedByE2EE: trustedByE2EE
                    )
                }
            }
        }
        // Self-heal LAN URL only when advertised by an authenticated 2xx response from the active gateway
        // (never from outer cleartext headers of an E2EE/relay host, never from unauthenticated health/pairing
        // paths, and never overwriting with an origin owned by an inactive sibling gateway profile).
        if canAcceptAdvertisedEndpoints,
           let rawLanHeader = http.value(forHTTPHeaderField: "X-Antigravity-Lan-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
           !rawLanHeader.isEmpty {
            let lanHeader = rawLanHeader.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            if !lanHeader.isEmpty,
               !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(URL(string: lanHeader)),
               Self.isValidAdvertisedLanURL(lanHeader) {
                Task { @MainActor in
                    guard GatewayRuntimeState.shared.epoch == expectedEpoch else { return }
                    guard !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(targetURL),
                          !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(URL(string: lanHeader)) else {
                        return
                    }
                    if AppSettings.shared.applyAdvertisedLanURL(lanHeader, syncWidget: true) {
                        ConnectionManager.shared.noteLanURLHealedAndPromoteIfEligible()
                    }
                }
            }
        }
        
        var fields: [String: String] = [:]
        for (k, v) in http.allHeaderFields {
            fields["\(k)"] = "\(v)"
        }
        // If low-level NWConnection pinned cellular was used, or phone is on cellular network without Wi-Fi
        let usedCellular = forcedCellular || (isCellular && !isWifi)
        fields["X-Antigravity-Interface"] = usedCellular ? "cellular" : "wifi"
        if !trustedByE2EE && CloudflareAccessAuth.isCloudflareAccessRejection(response: http, data: data) {
            fields["X-Mgy-Error"] = CloudflareAccessAuth.errorCode
        }
        return HTTPURLResponse(
            url: targetURL,
            statusCode: http.statusCode,
            httpVersion: "HTTP/1.1",
            headerFields: fields
        ) ?? response
    }
    
    nonisolated public static func extractHost(from raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return "" }
        if let url = URL(string: trimmed.contains("://") ? trimmed : "http://\(trimmed)"),
           let host = url.host {
            return host.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        }
        var clean = trimmed
        if let schemeRange = clean.range(of: "://") {
            clean = String(clean[schemeRange.upperBound...])
        }
        if let slashIdx = clean.firstIndex(of: "/") {
            clean = String(clean[..<slashIdx])
        }
        if clean.hasPrefix("["), let end = clean.firstIndex(of: "]") {
            return String(clean[clean.index(after: clean.startIndex)..<end]).lowercased()
        }
        if clean.filter({ $0 == ":" }).count == 1, let colonIdx = clean.lastIndex(of: ":") {
            let port = clean[clean.index(after: colonIdx)...]
            if !port.isEmpty && port.allSatisfy({ $0.isNumber }) {
                clean = String(clean[..<colonIdx])
            }
        }
        return clean.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
    }
    
    nonisolated internal static func parseStrictIPv4(_ host: String) -> (UInt8, UInt8, UInt8, UInt8)? {
        guard !host.isEmpty else { return nil }
        guard host.unicodeScalars.allSatisfy({ ($0.value >= 0x30 && $0.value <= 0x39) || $0.value == 0x2E }) else {
            return nil
        }
        let parts = host.split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 4 else { return nil }
        var octets: [UInt8] = []
        octets.reserveCapacity(4)
        for part in parts {
            guard !part.isEmpty, part.count <= 3 else { return nil }
            if part.count > 1 && part.first == "0" { return nil }
            guard let val = UInt8(part) else { return nil }
            octets.append(val)
        }
        var addr = in_addr()
        guard host.withCString({ inet_pton(AF_INET, $0, &addr) }) == 1 else {
            return nil
        }
        return (octets[0], octets[1], octets[2], octets[3])
    }

    nonisolated internal static func parseStrictIPv6Bytes(_ clean: String) -> [UInt8]? {
        guard !clean.isEmpty else { return nil }
        let parts = clean.split(separator: "%", maxSplits: 1, omittingEmptySubsequences: false)
        let noZone = String(parts[0])
        if parts.count == 2 {
            let zone = parts[1]
            guard !zone.isEmpty,
                  zone.unicodeScalars.allSatisfy({
                      ($0.value >= 0x30 && $0.value <= 0x39) ||
                      ($0.value >= 0x41 && $0.value <= 0x5A) ||
                      ($0.value >= 0x61 && $0.value <= 0x7A) ||
                      $0.value == 0x2D || $0.value == 0x5F || $0.value == 0x2E
                  }) else {
                return nil
            }
        }
        guard noZone.contains(":") else { return nil }
        var addr = in6_addr()
        guard noZone.withCString({ inet_pton(AF_INET6, $0, &addr) }) == 1 else {
            return nil
        }
        return withUnsafeBytes(of: &addr) { Array($0) }
    }

    nonisolated private static func isPrivateOrLoopbackIPv4(_ octets: (UInt8, UInt8, UInt8, UInt8)) -> Bool {
        let (a, b, _, _) = octets
        if a == 10 || a == 127 { return true }
        if a == 192 && b == 168 { return true }
        if a == 172 && b >= 16 && b <= 31 { return true }
        return false
    }

    nonisolated private static func isTailscaleIPv4(_ octets: (UInt8, UInt8, UInt8, UInt8)) -> Bool {
        octets.0 == 100 && octets.1 >= 64 && octets.1 <= 127
    }

    nonisolated private static func extractIPv4MappedFromIPv6(_ bytes: [UInt8]) -> (UInt8, UInt8, UInt8, UInt8)? {
        guard bytes.count == 16,
              bytes[0..<10].allSatisfy({ $0 == 0 }),
              bytes[10] == 0xFF,
              bytes[11] == 0xFF else {
            return nil
        }
        return (bytes[12], bytes[13], bytes[14], bytes[15])
    }

    nonisolated private static func isLoopbackIPv6(_ bytes: [UInt8]) -> Bool {
        bytes.count == 16 && bytes[0..<15].allSatisfy({ $0 == 0 }) && bytes[15] == 1
    }

    nonisolated private static func isTailscaleIPv6Bytes(_ bytes: [UInt8]) -> Bool {
        bytes.count == 16
            && bytes[0] == 0xFD
            && bytes[1] == 0x7A
            && bytes[2] == 0x11
            && bytes[3] == 0x5C
            && bytes[4] == 0xA1
            && bytes[5] == 0xE0
    }

    nonisolated private static func isPrivateLanIPv6Bytes(_ bytes: [UInt8]) -> Bool {
        guard bytes.count == 16, !isTailscaleIPv6Bytes(bytes) else { return false }
        // ULA fc00::/7 or Link-Local fe80::/10
        return (bytes[0] & 0xFE) == 0xFC || (bytes[0] == 0xFE && (bytes[1] & 0xC0) == 0x80)
    }

    nonisolated public static func isLocalOrPrivateHost(_ host: String) -> Bool {
        let clean = extractHost(from: host)
        if clean.isEmpty { return false }
        if clean == "localhost" || (clean.count > 6 && clean.hasSuffix(".local")) {
            return true
        }
        // Strict IPv4 check (rejects non-IP hostnames such as 10.attacker.com / 192.168.attacker.com)
        if let octets = parseStrictIPv4(clean) {
            return isPrivateOrLoopbackIPv4(octets) || isTailscaleIPv4(octets)
        }
        // Strict IPv6 check via inet_pton (loopback ::1, ULA fc00::/7, Link-Local fe80::/10, Tailscale, IPv4-mapped)
        if let bytes = parseStrictIPv6Bytes(clean) {
            if isLoopbackIPv6(bytes) || isTailscaleIPv6Bytes(bytes) || isPrivateLanIPv6Bytes(bytes) {
                return true
            }
            if let mapped = extractIPv4MappedFromIPv6(bytes) {
                return isPrivateOrLoopbackIPv4(mapped) || isTailscaleIPv4(mapped)
            }
            return false
        }
        // Tailscale MagicDNS (*.ts.net)
        if isTailscaleHost(clean) {
            return true
        }
        return false
    }

    /// Tailscale virtual IPs / MagicDNS hosts: reachable from ANY network (Wi-Fi or cellular)
    /// because the WireGuard tunnel stays up across interface changes.
    nonisolated public static func isTailscaleHost(_ host: String) -> Bool {
        let clean = extractHost(from: host)
        if clean.isEmpty { return false }
        if clean == "ts.net" || (clean.count > 7 && clean.hasSuffix(".ts.net")) { return true }
        // Tailscale CGNAT range 100.64.0.0/10
        if let octets = parseStrictIPv4(clean) {
            return isTailscaleIPv4(octets)
        }
        // Tailscale IPv6 fd7a:115c:a1e0::/48 (or IPv4-mapped CGNAT)
        if let bytes = parseStrictIPv6Bytes(clean) {
            if isTailscaleIPv6Bytes(bytes) { return true }
            if let mapped = extractIPv4MappedFromIPv6(bytes) {
                return isTailscaleIPv4(mapped)
            }
        }
        return false
    }

    /// Hosts reachable ONLY on the same physical LAN (RFC1918 / loopback / .local),
    /// excluding Tailscale virtual addresses which work on cellular too.
    nonisolated public static func isLanOnlyHost(_ host: String) -> Bool {
        isLocalOrPrivateHost(host) && !isTailscaleHost(host)
    }

    /// Determines whether a request mutates server state and must never be silently retried on timeout/failure
    nonisolated public static func isNonIdempotentRequest(method: String, path: String) -> Bool {
        let m = method.uppercased()
        guard m == "POST" || m == "PUT" || m == "DELETE" || m == "PATCH" else {
            return false
        }
        if path.contains("SendUserCascadeMessage") ||
           path.contains("gateway/cascade/new") ||
           path.contains("gateway/btw/start") ||
           path.contains("gateway/btw/reply") ||
           path.contains("gateway/cascade/interaction") {
            return true
        }
        return false
    }

    private struct GatewayConfigCacheState: Sendable {
        var hosts: Set<String> = []
        var origins: Set<String> = []
        var loaded: Bool = false
    }

    private static let gatewayConfigCacheLock = OSAllocatedUnfairLock(initialState: GatewayConfigCacheState())
    private static let gatewayConfigObserverToken: NSObjectProtocol = NotificationCenter.default.addObserver(
        forName: UserDefaults.didChangeNotification,
        object: UserDefaults.standard,
        queue: nil
    ) { _ in
        NetworkTransport.invalidateConfiguredGatewayCache()
    }

    public static func invalidateConfiguredGatewayCache() {
        gatewayConfigCacheLock.withLock { $0.loaded = false }
    }

    private static func snapshotConfiguredGatewayConfig() -> (hosts: Set<String>, origins: Set<String>) {
        _ = gatewayConfigObserverToken
        if let cached = gatewayConfigCacheLock.withLock({ state -> (Set<String>, Set<String>)? in
            state.loaded ? (state.hosts, state.origins) : nil
        }) {
            return cached
        }
        let keys = [
            "antigravity.server_url",
            "antigravity.primary_cloud_url",
            "antigravity.lan_server_url",
            "antigravity.relay_server_url",
            "antigravity.custom_server_url",
            "antigravity.active_server_url"
        ]
        var hosts = Set<String>()
        var origins = Set<String>()
        let defaults = UserDefaults.standard
        for key in keys {
            guard let raw = defaults.string(forKey: key)?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !raw.isEmpty else {
                continue
            }
            let h = extractHost(from: raw)
            if !h.isEmpty {
                hosts.insert(h)
            }
            if let parsed = URL(string: raw),
               let scheme = parsed.scheme?.lowercased(),
               (scheme == "http" || scheme == "https") {
                let host = (parsed.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
                if !host.isEmpty {
                    let port = parsed.port ?? (scheme == "https" ? 443 : 80)
                    origins.insert("\(scheme)://\(host):\(port)")
                }
            }
        }
        let finalHosts = hosts
        let finalOrigins = origins
        gatewayConfigCacheLock.withLock { state in
            state.hosts = finalHosts
            state.origins = finalOrigins
            state.loaded = true
        }
        return (finalHosts, finalOrigins)
    }

    nonisolated public static func configuredGatewayHosts() -> Set<String> {
        snapshotConfiguredGatewayConfig().hosts
    }

    nonisolated public static func configuredGatewayOrigins() -> Set<String> {
        snapshotConfiguredGatewayConfig().origins
    }

    nonisolated public static func isConfiguredGatewayOrigin(_ url: URL?) -> Bool {
        guard let url,
              let scheme = url.scheme?.lowercased(),
              (scheme == "http" || scheme == "https") else {
            return false
        }
        let host = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        guard !host.isEmpty else { return false }
        if host == "demo.antigravity.local" {
            return true
        }
        let port = url.port ?? (scheme == "https" ? 443 : 80)
        return configuredGatewayOrigins().contains("\(scheme)://\(host):\(port)")
    }

    nonisolated public static func isConfiguredOrLocalGatewayHost(_ host: String) -> Bool {
        let clean = extractHost(from: host)
        if clean.isEmpty { return false }
        if clean == "demo.antigravity.local" {
            return true
        }
        return configuredGatewayHosts().contains(clean)
    }

    nonisolated private static func isOfficialManagedHost(_ host: String) -> Bool {
        let clean = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        if clean == "multigravity.app" || clean.hasSuffix(".multigravity.app")
            || clean == "jiuge.space" || clean.hasSuffix(".jiuge.space") {
            return true
        }
        return RelayPoolResolver.shared.isPoolDomainHost(clean)
    }

    nonisolated private static let publicAndDynamicDNSSuffixes: Set<String> = [
        // Common multi-label public TLDs (eTLDs)
        "co.uk", "org.uk", "ac.uk", "gov.uk", "me.uk", "net.uk",
        "com.cn", "net.cn", "org.cn", "gov.cn", "edu.cn", "ac.cn",
        "com.hk", "org.hk", "net.hk", "edu.hk", "gov.hk",
        "com.tw", "org.tw", "net.tw", "edu.tw", "gov.tw", "idv.tw",
        "co.jp", "or.jp", "ne.jp", "ac.jp", "go.jp", "ed.jp",
        "co.kr", "or.kr", "ne.kr", "go.kr",
        "com.au", "net.au", "org.au", "edu.au", "gov.au",
        "co.nz", "com.sg", "com.my", "com.br", "com.mx", "com.ar",
        "co.in", "net.in", "org.in", "co.za", "co.id", "co.il",
        "com.tr", "com.ua", "com.vn", "com.ph", "com.pl", "eu.org",
        // Shared dynamic DNS, tunnel, and PaaS multi-tenant suffixes
        "trycloudflare.com", "cfargotunnel.com", "multigravity.app", "jiuge.space",
        "duckdns.org", "ddns.net", "ddnsking.com", "no-ip.org", "no-ip.biz", "no-ip.info",
        "hopto.org", "zapto.org", "sytes.net", "myftp.org", "myftp.biz",
        "dynv6.net", "dyndns.org", "afraid.org", "mooo.com", "freeddns.org",
        "ts.net", "tailscale.net", "ngrok.io", "ngrok.app", "ngrok-free.app", "ngrok-free.dev",
        "localtunnel.me", "serveo.net", "localhost.run", "pinggy.link", "zrok.io",
        "github.io", "gitlab.io", "pages.dev", "workers.dev", "vercel.app", "netlify.app",
        "fly.dev", "onrender.com", "herokuapp.com", "railway.app", "azurewebsites.net",
        "appspot.com", "web.app", "firebaseapp.com", "cloudfront.net", "amazonaws.com",
        "synology.me", "direct.quickconnect.to", "quickconnect.to", "myqnapcloud.com",
        "asuscomm.com", "tplinkdns.com", "oray.net", "vicp.fun", "3322.org", "f3322.net"
    ]

    nonisolated internal static func isPublicOrDynamicDNSSuffix(_ parentDomain: String) -> Bool {
        let clean = parentDomain.trimmingCharacters(in: CharacterSet(charactersIn: ".")).lowercased()
        if clean.isEmpty { return true }
        if publicAndDynamicDNSSuffixes.contains(clean) {
            return true
        }
        return isSharedMultiTenantHost(clean)
    }

    nonisolated private static func isSharedMultiTenantHost(_ host: String) -> Bool {
        let clean = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        if clean == "trycloudflare.com" || clean.hasSuffix(".trycloudflare.com") {
            return true
        }
        return isOfficialManagedHost(clean)
    }

    nonisolated internal static func isOfficialOrQuickTunnelHost(_ host: String) -> Bool {
        isSharedMultiTenantHost(host)
    }

    nonisolated public static func isValidAdvertisedCloudURL(_ raw: String, trustedByE2EE: Bool = false) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = URL(string: trimmed),
              url.scheme?.lowercased() == "https",
              url.user == nil,
              url.password == nil,
              let host = url.host?.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased(),
              !host.isEmpty,
              !isLocalOrPrivateHost(host) else {
            return false
        }
        // Authenticated inside our own gateway's AES-256-GCM E2EE envelope:
        // safely allows future VPS pool nodes on any public HTTPS domain without requiring an app update.
        if trustedByE2EE {
            return true
        }
        let configured = configuredGatewayHosts()
        if configured.contains(host) {
            return true
        }
        // Never allow wildcard/sibling matching on shared multi-tenant suffixes (trycloudflare.com,
        // multigravity.app, jiuge.space, or dispatcher pool domains). For official managed domains,
        // require matching the paired gateway's existing SID (r-<sid>.* or <sid>.*).
        if isSharedMultiTenantHost(host) {
            guard isOfficialManagedHost(host),
                  let candidateSID = RelayPoolResolver.extractSID(from: "https://\(host)") else {
                return false
            }
            let configuredSIDs = Set(
                configured
                    .filter { isOfficialManagedHost($0) }
                    .compactMap { RelayPoolResolver.extractSID(from: "https://\($0)") }
            )
            return configuredSIDs.contains(candidateSID)
        }
        // Allow sibling subdomains ONLY under an already-paired private custom domain (e.g. a.example.com -> b.example.com)
        let parts = host.split(separator: ".")
        if parts.count >= 3 {
            let parentDomain = parts.dropFirst().joined(separator: ".")
            if !Self.isPublicOrDynamicDNSSuffix(parentDomain) {
                let parentSuffix = "." + parentDomain
                if configured.contains(where: { $0.hasSuffix(parentSuffix) && !isSharedMultiTenantHost($0) }) {
                    return true
                }
            }
        }
        return false
    }

    /// Validates a gateway-advertised private LAN URL (from `X-Antigravity-Lan-URL` or `/api/v1/auth/endpoints`).
    /// Accepts only RFC1918 / ULA / `.local` HTTP(S) origins without credentials, rejecting loopback, link-local, and public hosts.
    nonisolated public static func isValidAdvertisedLanURL(_ raw: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = URL(string: trimmed),
              let scheme = url.scheme?.lowercased(),
              (scheme == "http" || scheme == "https"),
              url.user == nil,
              url.password == nil,
              let rawHost = url.host else {
            return false
        }
        let host = rawHost.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        guard !host.isEmpty, host != "localhost" else {
            return false
        }
        if let octets = parseStrictIPv4(host) {
            if octets.0 == 127 || (octets.0 == 169 && octets.1 == 254) {
                return false
            }
            return isPrivateOrLoopbackIPv4(octets)
        }
        if let bytes = parseStrictIPv6Bytes(host) {
            if isLoopbackIPv6(bytes) || isTailscaleIPv6Bytes(bytes) {
                return false
            }
            if bytes[0] == 0xFE && (bytes[1] & 0xC0) == 0x80 {
                return false
            }
            if let mapped = extractIPv4MappedFromIPv6(bytes) {
                if mapped.0 == 127 || (mapped.0 == 169 && mapped.1 == 254) {
                    return false
                }
                return isPrivateOrLoopbackIPv4(mapped)
            }
            return (bytes[0] & 0xFE) == 0xFC
        }
        return isLanOnlyHost(host)
    }

    @concurrent
    private func sendRaw(_ req: URLRequest, preferCellular: Bool) async throws -> (Data, URLResponse, Bool) {
        if Self.requiresCleartextATSBypass(req.url) {
            let (data, response) = try await sendCleartextHTTP(req)
            return (data, response, preferCellular || isCellular)
        }
        if let url = req.url, url.scheme?.lowercased() == "https", CloudflareAnycastAccelerator.isCloudflareTunnelHost(url.host ?? "") {
            CloudflareAnycastAccelerator.shared.triggerProbeIfNeeded(force: false)
            if let anycastIP = CloudflareAnycastAccelerator.verifiedPrimaryIP {
                do {
                    let (data, response) = try await sendCloudflareAcceleratedHTTPS(req, anycastIP: anycastIP)
                    if let http = response as? HTTPURLResponse,
                       http.statusCode == 403,
                       CloudflareAnycastAccelerator.isError1034Body(data) {
                        CloudflareAnycastAccelerator.shared.reportEdgeRestricted(ip: anycastIP)
                        await AcceleratedConnectionPool.shared.evict(ip: anycastIP)
                        // Fall through to system URLSession
                    } else {
                        return (data, response, false)
                    }
                } catch AnycastDispatchError.failedAfterDispatch(let underlying) {
                    // Request bytes were already transmitted to the Anycast edge. Never silently replay
                    // after a full response timeout (avoids doubling wait to 180s and duplicate non-idempotent
                    // writes such as /gateway/btw/start) or replay non-idempotent requests.
                    let isTimedOut = (underlying as? URLError)?.code == .timedOut
                    if isTimedOut || !Self.isIdempotentForTransientRetry(req) {
                        throw underlying
                    }
                    // Safe read / explicitly idempotent request that hit a mid-flight transport reset:
                    // fall back to system URLSession.
                } catch {
                    if error is CancellationError || (error as? URLError)?.code == .cancelled {
                        throw error
                    }
                    // Pre-dispatch failure (TCP/TLS handshake or write failure before dispatch):
                    // smoothly fall back to system URLSession.
                }
            }
        }
        let session = Self.shouldUseExtendedTimeoutSession(timeoutInterval: req.timeoutInterval)
            ? extendedTimeoutSession
            : fallbackSession
        let (data, response) = try await session.data(for: req)
        return (data, response, false)
    }

    private static func isIdempotentForTransientRetry(_ req: URLRequest) -> Bool {
        let method = (req.httpMethod ?? "GET").uppercased()
        if method == "GET" || method == "HEAD" || method == "OPTIONS" {
            return true
        }
        // Requests carrying explicit server-deduplicated idempotency IDs (e.g. SendUserCascadeMessage
        // and createCascade via X-Client-Message-Id) can be retried safely without duplicating messages.
        if let cmid = req.value(forHTTPHeaderField: "X-Client-Message-Id")?.trimmingCharacters(in: .whitespacesAndNewlines),
           !cmid.isEmpty {
            return true
        }
        if let idem = req.value(forHTTPHeaderField: "Idempotency-Key")?.trimmingCharacters(in: .whitespacesAndNewlines),
           !idem.isEmpty {
            return true
        }
        guard let path = req.url?.path else { return false }
        // Attachment uploads are SHA-256 content-addressed and deduplicated on the gateway, so retry is safe.
        if path.hasSuffix("/api/v1/attachments") {
            return true
        }
        let safeReadSuffixes = [
            "/GetAllCascadeTrajectories",
            "/GetCascadeTrajectory",
            "/GetCascadeTrajectorySteps",
            "/GetAuthStatus",
            "/GetCascadeNuxes",
            "/GetUserStatus",
            "/SearchConversations",
            "/GetModelConfigs",
            "/GetAvailableCascadePlugins",
            "/GetMcpServerStates"
        ]
        return safeReadSuffixes.contains(where: { path.hasSuffix($0) })
    }

    private static func isRelayTunnelBusy(statusCode: Int, data: Data) -> Bool {
        guard statusCode == 429 else { return false }
        let snippet = String(data: data.prefix(256), encoding: .utf8)?.lowercased() ?? ""
        return snippet.contains("tunnel_busy")
    }

    private static func isGatewayUpstreamUnavailableResponse(statusCode: Int, headers: [AnyHashable: Any]? = nil, data: Data) -> Bool {
        guard statusCode == 503 else { return false }
        if let headers,
           let mgyErr = headers.first(where: { String(describing: $0.key).caseInsensitiveCompare("X-Mgy-Error") == .orderedSame })?.value,
           String(describing: mgyErr).trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "upstream_not_connected" {
            return true
        }
        let snippet = String(data: data.prefix(320), encoding: .utf8)?.lowercased() ?? ""
        return snippet.contains("upstream_not_connected") ||
            snippet.contains("antigravity upstream not connected") ||
            snippet.contains("language_server is not connected") ||
            snippet.contains("language_server not connected")
    }

    private static func isOuterRelayRetryableStatus(_ statusCode: Int, data: Data) -> (retryable: Bool, preGateway: Bool) {
        switch statusCode {
        case 503:
            if isGatewayUpstreamUnavailableResponse(statusCode: statusCode, data: data) {
                return (false, false)
            }
            // Relay `gateway_offline` / `relay_capacity_full` (or edge 503): never reached mgy gateway.
            return (true, true)
        case 530:
            // Cloudflare Argo Tunnel offline (e.g. error code 1033 after legacy CF tunnel retirement): never reached mgy gateway.
            return (true, true)
        case 429:
            return isRelayTunnelBusy(statusCode: statusCode, data: data) ? (true, true) : (false, false)
        case 502, 520, 521, 522, 523, 524:
            // Relay `gateway_unreachable` (e.g. single dead yamux slot) or Cloudflare edge blip.
            return (true, false)
        default:
            return (false, false)
        }
    }

    private static func isRetryableTransportError(_ error: Error) -> Bool {
        guard let urlErr = error as? URLError else { return false }
        switch urlErr.code {
        case .networkConnectionLost, .cannotConnectToHost, .cannotFindHost, .dnsLookupFailed, .secureConnectionFailed:
            return true
        default:
            return false
        }
    }

    private static func rewrittenRequest(_ req: URLRequest, toBaseURL base: URL) -> URLRequest? {
        guard let orig = req.url,
              var comps = URLComponents(url: orig, resolvingAgainstBaseURL: false),
              let scheme = base.scheme,
              let host = base.host else {
            return nil
        }
        comps.scheme = scheme
        comps.host = host
        comps.port = base.port
        guard let newURL = comps.url else { return nil }
        var copy = req
        if !Self.isSameOrigin(orig, newURL) {
            CloudflareAccessAuth.stripHeaders(from: &copy)
        }
        copy.url = newURL
        return copy
    }

    private static func isInvalidInnerRequestError(statusCode: Int, data: Data) -> Bool {
        guard statusCode == 400 else { return false }
        let snippet = String(data: data.prefix(256), encoding: .utf8)?.lowercased() ?? ""
        return snippet.contains("invalid_inner_request")
    }

    @concurrent
    private func sendOverE2EEOnce(
        _ req: URLRequest,
        preferCellular: Bool,
        reqEpoch: UInt64,
        forceLegacyJSON: Bool = false,
        retriedClockSkew: Bool = false
    ) async throws -> (data: Data, response: URLResponse, outerStatus: Int?) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch else {
            throw CancellationError()
        }
        let wrapped = try E2EECrypto.shared.wrapHTTPRequestDetailed(req, forceLegacyJSON: forceLegacyJSON)
        var outerReq = wrapped.outerRequest
        CloudflareAccessAuth.applyHeaders(to: &outerReq)
        let (outerData, outerResp, usedCellular) = try await sendRaw(outerReq, preferCellular: preferCellular)
        guard let outerHTTP = outerResp as? HTTPURLResponse else {
            return (outerData, decorateResponse(outerResp, url: originalURL, data: outerData, forcedCellular: usedCellular, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), nil)
        }
        if outerHTTP.statusCode != 200 {
            if !retriedClockSkew,
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: outerHTTP.statusCode, data: outerData) {
                E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
                return try await sendOverE2EEOnce(
                    req,
                    preferCellular: preferCellular,
                    reqEpoch: reqEpoch,
                    forceLegacyJSON: forceLegacyJSON,
                    retriedClockSkew: true
                )
            }
            if wrapped.usedBinaryFrame && !forceLegacyJSON && GatewayRuntimeState.shared.epoch == reqEpoch && Self.isInvalidInnerRequestError(statusCode: outerHTTP.statusCode, data: outerData) {
                if let host = originalURL.host {
                    E2EECrypto.shared.clearHostBinaryRequestSupport(host)
                }
                return try await sendOverE2EEOnce(
                    req,
                    preferCellular: preferCellular,
                    reqEpoch: reqEpoch,
                    forceLegacyJSON: true,
                    retriedClockSkew: retriedClockSkew
                )
            }
            return (outerData, decorateResponse(outerHTTP, url: originalURL, data: outerData, forcedCellular: usedCellular, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), outerHTTP.statusCode)
        }
        if GatewayRuntimeState.shared.epoch == reqEpoch {
            E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: originalURL)
        }
        let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
            encData: outerData,
            originalURL: originalURL,
            deviceID: wrapped.deviceID,
            key: wrapped.key
        )
        return (innerData, decorateResponse(innerResp, url: originalURL, forcedCellular: usedCellular, trustedByE2EE: true, authenticatedRequest: true, requestEpoch: reqEpoch), 200)
    }

    /// When on Wi-Fi and a public relay fails or returns 502/503, prefer switching to local LAN
    /// directly instead of spending seconds migrating across remote VPS pool nodes.
    private func tryLanFastFallback(for req: URLRequest, reqEpoch: UInt64) async -> (Data, URLResponse)? {
        guard !isCellular && isWifi, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else { return nil }
        guard let origHost = req.url?.host, !Self.isLocalOrPrivateHost(origHost) else { return nil }
        let switched = await ConnectionManager.shared.probeLanFastIfNeeded(force: true, timeout: 0.65)
        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return nil }
        let lanBase: URL? = await MainActor.run {
            guard GatewayRuntimeState.shared.epoch == reqEpoch else { return nil }
            guard let lanStr = AppSettings.shared.lanServerURL?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !lanStr.isEmpty,
                  let normalized = AppSettings.normalize(raw: lanStr),
                  Self.isLanOnlyHost(normalized.host ?? "") else {
                return nil
            }
            if switched { return normalized }
            // Also use LAN if another concurrent caller just elected LAN a moment ago.
            if let active = AppSettings.shared.activeServerURL,
               let activeURL = AppSettings.normalize(raw: active),
               Self.isLanOnlyHost(activeURL.host ?? "") {
                return activeURL
            }
            return nil
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch,
              let lanBase,
              let lanReq = Self.rewrittenRequest(req, toBaseURL: lanBase) else {
            return nil
        }
        do {
            let (data, response, usedCellular) = try await sendRaw(lanReq, preferCellular: false)
            return (data, decorateResponse(response, url: lanReq.url, forcedCellular: usedCellular, authenticatedRequest: Self.hasAuthCredentials(lanReq), requestEpoch: reqEpoch))
        } catch {
            return nil
        }
    }

    /// Sends an E2EE request with transparent recovery for relay-layer failures (`503 gateway_offline`,
    /// `502 gateway_unreachable`, `429 tunnel_busy`, or transient pre-response transport drops) so
    /// recoverable glitches heal silently without popping spurious errors in the UI.
    @concurrent
    private func sendOverE2EE(_ req: URLRequest, preferCellular: Bool, reqEpoch: UInt64) async throws -> (Data, URLResponse) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }

        let firstResult: (data: Data, response: URLResponse, outerStatus: Int?)
        do {
            firstResult = try await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
        } catch {
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == reqEpoch,
                  Self.isRetryableTransportError(error),
                  Self.isIdempotentForTransientRetry(req) else {
                throw error
            }
            if let lanRes = await tryLanFastFallback(for: req, reqEpoch: reqEpoch) {
                return lanRes
            }
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase) {
                let retried = try await sendOverE2EEOnce(migratedReq, preferCellular: preferCellular, reqEpoch: reqEpoch)
                return (retried.data, retried.response)
            }
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                throw CancellationError()
            }
            let retried = try await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
            return (retried.data, retried.response)
        }

        guard let outerStatus = firstResult.outerStatus, outerStatus != 200 else {
            return (firstResult.data, firstResult.response)
        }

        let classification = Self.isOuterRelayRetryableStatus(outerStatus, data: firstResult.data)
        let canRetry = classification.retryable && (classification.preGateway || Self.isIdempotentForTransientRetry(req))
        guard canRetry, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
            return (firstResult.data, firstResult.response)
        }

        // On Wi-Fi, if the cloud relay/tunnel returned 502/503/530, immediately prefer local LAN over remote relay retry.
        if (outerStatus == 503 || outerStatus == 502 || outerStatus == 530), let lanRes = await tryLanFastFallback(for: req, reqEpoch: reqEpoch) {
            return lanRes
        }

        var latest = firstResult
        var latestStatus = outerStatus

        // 1. Fast same-node retry for 502/429/edge blips (immediately rotates onto a healthy yamux slot).
        if latestStatus != 503 && latestStatus != 530 {
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (latest.data, latest.response)
            }
            if let attempt = try? await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch) {
                latest = attempt
                if attempt.outerStatus == 200 {
                    return (attempt.data, attempt.response)
                }
                if let nextStatus = attempt.outerStatus {
                    latestStatus = nextStatus
                }
            }
        }

        // 2. Stale-relay/tunnel migration via /api/relay/pool (e.g. gateway moved from legacy CF or lax-cf to jp1-direct).
        if (latestStatus == 503 || latestStatus == 502 || latestStatus == 530) && GatewayRuntimeState.shared.epoch == reqEpoch {
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase),
               let migrated = try? await sendOverE2EEOnce(migratedReq, preferCellular: preferCellular, reqEpoch: reqEpoch) {
                if migrated.outerStatus == 200 {
                    return (migrated.data, migrated.response)
                }
                latest = migrated
            } else if latestStatus == 503 && GatewayRuntimeState.shared.epoch == reqEpoch {
                // Gateway is still assigned to this relay node (brief tunnel reconnect window); retry once.
                try await Task.sleep(nanoseconds: 800_000_000)
                if GatewayRuntimeState.shared.epoch == reqEpoch,
                   let healed = try? await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch) {
                    latest = healed
                }
            }
        }

        return (latest.data, latest.response)
    }

    /// Streams an E2EE-encrypted file upload (`POST /api/v1/e2ee/rpc`) through a dedicated streaming
    /// uploader with long resource timeouts, real chunk-level progress (0...0.95), automatic `req-bin2`
    /// fallback for older gateways, and transparent retry/failover on transient drops or relay 502/503/429.
    @concurrent
    public func uploadOverE2EE(
        request: URLRequest,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)?,
        streamUpload: @escaping @Sendable (URLRequest, URL, (@Sendable (Double) -> Void)?) async throws -> (Data, URLResponse)
    ) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        return try await uploadOverE2EEInternal(
            request: request,
            fileURL: fileURL,
            reqEpoch: reqEpoch,
            forceLegacyJSON: false,
            onProgress: onProgress,
            streamUpload: streamUpload
        )
    }

    @concurrent
    private func uploadOverE2EEInternal(
        request: URLRequest,
        fileURL: URL,
        reqEpoch: UInt64,
        forceLegacyJSON: Bool,
        retriedClockSkew: Bool = false,
        retriedFreshEnvelope: Bool = false,
        onProgress: (@Sendable (Double) -> Void)?,
        streamUpload: @escaping @Sendable (URLRequest, URL, (@Sendable (Double) -> Void)?) async throws -> (Data, URLResponse)
    ) async throws -> (Data, URLResponse) {
        guard let originalURL = request.url else {
            throw URLError(.badURL)
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch,
              !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(originalURL) else {
            throw CancellationError()
        }

        let wrapped = try E2EECrypto.shared.wrapFileUploadToTempFile(
            request,
            fileURL: fileURL,
            forceLegacyJSON: forceLegacyJSON
        )
        defer { try? FileManager.default.removeItem(at: wrapped.tempFileURL) }

        func attempt(_ outerReq: URLRequest) async throws -> (data: Data, response: URLResponse, outerStatus: Int?) {
            var preparedOuter = outerReq
            CloudflareAccessAuth.applyHeaders(to: &preparedOuter)
            let (outerData, outerResp) = try await streamUpload(preparedOuter, wrapped.tempFileURL, onProgress)
            guard let outerHTTP = outerResp as? HTTPURLResponse else {
                return (outerData, decorateResponse(outerResp, url: originalURL, data: outerData, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), nil)
            }
            if outerHTTP.statusCode != 200 {
                return (outerData, decorateResponse(outerHTTP, url: originalURL, data: outerData, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), outerHTTP.statusCode)
            }
            if GatewayRuntimeState.shared.epoch == reqEpoch {
                E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: outerReq.url ?? originalURL)
            }
            let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
                encData: outerData,
                originalURL: originalURL,
                deviceID: wrapped.deviceID,
                key: wrapped.key
            )
            onProgress?(0.95)
            return (innerData, decorateResponse(innerResp, url: originalURL, trustedByE2EE: true, authenticatedRequest: true, requestEpoch: reqEpoch), 200)
        }

        let firstResult: (data: Data, response: URLResponse, outerStatus: Int?)
        do {
            firstResult = try await attempt(wrapped.outerRequest)
        } catch {
            guard !Task.isCancelled, !retriedFreshEnvelope, GatewayRuntimeState.shared.epoch == reqEpoch, Self.isRetryableTransportError(error) else {
                throw error
            }
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(request, toBaseURL: migratedBase) {
                return try await uploadOverE2EEInternal(
                    request: migratedReq,
                    fileURL: fileURL,
                    reqEpoch: reqEpoch,
                    forceLegacyJSON: forceLegacyJSON,
                    retriedClockSkew: retriedClockSkew,
                    retriedFreshEnvelope: true,
                    onProgress: onProgress,
                    streamUpload: streamUpload
                )
            }
            try await Task.sleep(nanoseconds: 300_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                throw CancellationError()
            }
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: true,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        guard let outerStatus = firstResult.outerStatus, outerStatus != 200 else {
            return (firstResult.data, firstResult.response)
        }

        if !retriedClockSkew,
           GatewayRuntimeState.shared.epoch == reqEpoch,
           let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: outerStatus, data: firstResult.data) {
            E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: true,
                retriedFreshEnvelope: retriedFreshEnvelope,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        if !retriedFreshEnvelope && GatewayRuntimeState.shared.epoch == reqEpoch && E2EECrypto.isReplayDetectedError(statusCode: outerStatus, data: firstResult.data) {
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: true,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        if wrapped.usedBinaryFrame && !forceLegacyJSON && GatewayRuntimeState.shared.epoch == reqEpoch && Self.isInvalidInnerRequestError(statusCode: outerStatus, data: firstResult.data) {
            if let host = originalURL.host {
                E2EECrypto.shared.clearHostBinaryRequestSupport(host)
            }
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: true,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: retriedFreshEnvelope,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        let classification = Self.isOuterRelayRetryableStatus(outerStatus, data: firstResult.data)
        guard classification.retryable, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
            return (firstResult.data, firstResult.response)
        }

        // For non-preGateway blips (e.g. 502 where gateway might have already recorded req_id), re-wrap with a fresh req_id.
        if !classification.preGateway && !retriedFreshEnvelope {
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (firstResult.data, firstResult.response)
            }
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: true,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        var latest = firstResult
        var latestStatus = outerStatus

        // 1. Fast same-node retry for 429 tunnel_busy (preGateway; never reached mgy replay cache).
        if latestStatus != 503 && latestStatus != 530 {
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (latest.data, latest.response)
            }
            if let retried = try? await attempt(wrapped.outerRequest) {
                latest = retried
                if retried.outerStatus == 200 {
                    return (retried.data, retried.response)
                }
                if let nextStatus = retried.outerStatus {
                    latestStatus = nextStatus
                }
            }
        }

        // 2. Stale-relay/tunnel migration via /api/relay/pool or brief 503 reconnect retry.
        if (latestStatus == 503 || latestStatus == 502 || latestStatus == 530) && GatewayRuntimeState.shared.epoch == reqEpoch {
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(wrapped.outerRequest, toBaseURL: migratedBase),
               let migrated = try? await attempt(migratedReq) {
                if migrated.outerStatus == 200 {
                    return (migrated.data, migrated.response)
                }
                latest = migrated
            } else if latestStatus == 503 && GatewayRuntimeState.shared.epoch == reqEpoch {
                try await Task.sleep(nanoseconds: 800_000_000)
                if GatewayRuntimeState.shared.epoch == reqEpoch,
                   let healed = try? await attempt(wrapped.outerRequest) {
                    latest = healed
                }
            }
        }

        return (latest.data, latest.response)
    }

    /// Sends a request using URLSession, except cleartext HTTP to Tailscale private tunnel nodes
    /// which App Transport Security blocks. Cleartext HTTP to public internet hosts is rejected.
    /// Requests targeting E2EE relay hosts are transparently wrapped inside AES-256-GCM envelopes.
    @concurrent
    public func send(request: URLRequest, preferCellular: Bool = false) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        if let url = req.url {
            if url.scheme?.lowercased() == "http" {
                let host = url.host ?? ""
                guard Self.isLocalOrPrivateHost(host) else {
                    throw URLError(.appTransportSecurityRequiresSecureConnection)
                }
            }
            let path = url.path
            let isUnscopedUtilityPath = (path == "/healthz" || path.hasPrefix("/api/v1/auth/pair") || path.hasPrefix("/api/v1/e2ee/pair"))
            if !isUnscopedUtilityPath && GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) {
                throw CancellationError()
            }
        }
        let isConfiguredOrigin = Self.isConfiguredGatewayOrigin(req.url)
        if isConfiguredOrigin && req.value(forHTTPHeaderField: "Accept-Language") == nil {
            req.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           let reqURL = req.url,
           !Self.isUnauthenticatedProbePath(reqURL.path),
           isConfiguredOrigin {
            if req.value(forHTTPHeaderField: "Authorization") == nil {
                req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
        }

        if (isConfiguredOrigin || Self.hasAuthCredentials(req)) && E2EECrypto.shared.requiresEncryption(url: req.url) {
            guard E2EECrypto.shared.isReady else {
                throw E2EEError.missingCredentials
            }
            do {
                return try await sendOverE2EE(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
            } catch {
                if (error as? URLError)?.code == .timedOut {
                    let path = req.url?.path ?? "?"
                    let host = req.url?.host ?? "?"
                    DiagnosticLogStore.shared.record(
                        tag: "Transport",
                        message: "E2EE timeout \(req.httpMethod ?? "GET") \(path) host=\(host) timeout=\(Int(req.timeoutInterval))s",
                        level: "ERROR"
                    )
                }
                throw error
            }
        }

        let (data, response, usedCellular): (Data, URLResponse, Bool)
        do {
            CloudflareAccessAuth.applyHeaders(to: &req)
            (data, response, usedCellular) = try await sendRaw(req, preferCellular: preferCellular)
        } catch {
            if (error as? URLError)?.code == .timedOut {
                let path = req.url?.path ?? "?"
                let host = req.url?.host ?? "?"
                DiagnosticLogStore.shared.record(
                    tag: "Transport",
                    message: "HTTP timeout \(req.httpMethod ?? "GET") \(path) host=\(host) timeout=\(Int(req.timeoutInterval))s",
                    level: "ERROR"
                )
            }
            throw error
        }
        // Auto-recover if a custom relay domain enforces E2EE with HTTP 426 Upgrade Required
        if let http = response as? HTTPURLResponse,
           http.statusCode == 426,
           isConfiguredOrigin,
           E2EECrypto.shared.isReady,
           let host = req.url?.host,
           !Self.isLocalOrPrivateHost(host),
           req.url?.path.hasPrefix("/api/v1/e2ee/") != true {
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (data, decorateResponse(response, url: req.url, forcedCellular: usedCellular, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
            }
            E2EECrypto.shared.markHostRequiresE2EE(host)
            return try await sendOverE2EE(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
        }
        // Auto-migrate if a legacy cloud/tunnel endpoint returns 502/503/530 (e.g. Cloudflare Tunnel 1033 after
        // legacy CF retirement) while local LAN or an E2EE relay pool node is live
        // (never treat a gateway-generated 503 upstream_not_connected as an offline relay node).
        if let http = response as? HTTPURLResponse,
           (http.statusCode == 503 || http.statusCode == 530 || (http.statusCode == 502 && Self.isIdempotentForTransientRetry(req))),
           !Self.isGatewayUpstreamUnavailableResponse(statusCode: http.statusCode, headers: http.allHeaderFields, data: data),
           GatewayRuntimeState.shared.epoch == reqEpoch,
           let reqURL = req.url,
           reqURL.path != "/healthz",
           !reqURL.path.hasPrefix("/api/v1/e2ee/"),
           isConfiguredOrigin,
           let host = reqURL.host,
           !Self.isLocalOrPrivateHost(host) {
            if let lanRes = await tryLanFastFallback(for: req, reqEpoch: reqEpoch) {
                DiagnosticLogStore.shared.record(tag: "Transport", message: "HTTP \(http.statusCode) on \(host) -> fast fallback to LAN")
                return lanRes
            }
            if E2EECrypto.shared.isReady,
               let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: reqURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase) {
                DiagnosticLogStore.shared.record(tag: "Transport", message: "HTTP \(http.statusCode) on \(host) -> migrated to \(migratedBase.host ?? "?")")
                if E2EECrypto.shared.requiresEncryption(url: migratedReq.url) {
                    guard E2EECrypto.shared.isReady else {
                        throw E2EEError.missingCredentials
                    }
                    return try await sendOverE2EE(migratedReq, preferCellular: preferCellular, reqEpoch: reqEpoch)
                }
                let (mData, mResp, mCell) = try await sendRaw(migratedReq, preferCellular: preferCellular)
                return (mData, decorateResponse(mResp, url: migratedReq.url, forcedCellular: mCell, authenticatedRequest: Self.hasAuthCredentials(migratedReq), requestEpoch: reqEpoch))
            }
        }
        return (data, decorateResponse(response, url: req.url, data: data, forcedCellular: usedCellular, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
    }

    /// Sends a side-effect-free request using an explicit `GatewayRequestContext` (for background multi-gateway
    /// summary probes, cross-gateway push token sync, and lock-screen quick approvals).
    /// Never reads or mutates global active gateway credentials, active URLs, or 401 revocation broadcasts.
    @concurrent
    public func send(
        request: URLRequest,
        context: GatewayRequestContext,
        preferCellular: Bool = false
    ) async throws -> (Data, URLResponse) {
        var req = request
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        if originalURL.scheme?.lowercased() == "http" {
            let host = originalURL.host ?? ""
            guard Self.isLocalOrPrivateHost(host) else {
                throw URLError(.appTransportSecurityRequiresSecureConnection)
            }
        }
        if req.value(forHTTPHeaderField: "Accept-Language") == nil {
            req.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
        }
        if let token = context.deviceToken, !token.isEmpty, !Self.isUnauthenticatedProbePath(originalURL.path) {
            if req.value(forHTTPHeaderField: "Authorization") == nil {
                req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
        }

        func sendContextE2EEOnce(forceLegacyJSON: Bool, retriedClockSkew: Bool = false) async throws -> (Data, URLResponse) {
            let wrapped = try E2EECrypto.shared.wrapHTTPRequestDetailed(
                req,
                context: context,
                forceLegacyJSON: forceLegacyJSON
            )
            var outerReq = wrapped.outerRequest
            CloudflareAccessAuth.applyHeaders(to: &outerReq, context: context)
            let (outerData, outerResp, _) = try await sendRaw(outerReq, preferCellular: preferCellular)
            guard let outerHTTP = outerResp as? HTTPURLResponse else {
                return (outerData, outerResp)
            }
            if outerHTTP.statusCode != 200 {
                if !retriedClockSkew,
                   let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: outerHTTP.statusCode, data: outerData) {
                    E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
                    return try await sendContextE2EEOnce(forceLegacyJSON: forceLegacyJSON, retriedClockSkew: true)
                }
                if wrapped.usedBinaryFrame && !forceLegacyJSON && Self.isInvalidInnerRequestError(statusCode: outerHTTP.statusCode, data: outerData) {
                    if let host = originalURL.host {
                        E2EECrypto.shared.clearHostBinaryRequestSupport(host)
                    }
                    return try await sendContextE2EEOnce(forceLegacyJSON: true, retriedClockSkew: retriedClockSkew)
                }
                return (outerData, outerHTTP)
            }
            E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: originalURL)
            let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
                encData: outerData,
                originalURL: originalURL,
                deviceID: wrapped.deviceID,
                key: wrapped.key
            )
            if (200...299).contains(innerResp.statusCode),
               !Self.isExcludedEndpointHealPath(originalURL.path) {
                if let rawCloud = innerResp.value(forHTTPHeaderField: "X-Antigravity-Cloud-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !rawCloud.isEmpty,
                   Self.isValidAdvertisedCloudURL(rawCloud, trustedByE2EE: true) {
                    let profileId = context.profileId
                    Task { @MainActor in
                        GatewayProfileStore.shared.updateCloudURL(profileId: profileId, cloudURL: rawCloud)
                    }
                }
                if let rawLan = innerResp.value(forHTTPHeaderField: "X-Antigravity-Lan-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !rawLan.isEmpty,
                   Self.isValidAdvertisedLanURL(rawLan) {
                    let profileId = context.profileId
                    Task { @MainActor in
                        GatewayProfileStore.shared.updateLanURL(profileId: profileId, lanURL: rawLan)
                    }
                }
            }
            return (innerData, innerResp)
        }

        if context.requiresEncryption(url: originalURL) {
            guard context.isE2EEReady else {
                throw E2EEError.missingCredentials
            }
            return try await sendContextE2EEOnce(forceLegacyJSON: false)
        }

        CloudflareAccessAuth.applyHeaders(to: &req, context: context)
        let (data, response, _) = try await sendRaw(req, preferCellular: preferCellular)
        if let http = response as? HTTPURLResponse {
            if http.statusCode == 426,
               context.isE2EEReady,
               let host = originalURL.host,
               !Self.isLocalOrPrivateHost(host),
               !originalURL.path.hasPrefix("/api/v1/e2ee/") {
                let profileId = context.profileId
                Task { @MainActor in
                    GatewayProfileStore.shared.markE2EEHost(profileId: profileId, host: host)
                }
                return try await sendContextE2EEOnce(forceLegacyJSON: false)
            }
            let cleanHost = Self.extractHost(from: originalURL.host ?? "")
            let isUntrustedRelayHost = !cleanHost.isEmpty
                && !Self.isLocalOrPrivateHost(cleanHost)
                && (cleanHost.hasPrefix("r-") || context.e2eeRequiredHosts.contains(cleanHost) || E2EECrypto.shared.isRelayHost(cleanHost))
            if (200...299).contains(http.statusCode),
               !Self.isExcludedEndpointHealPath(originalURL.path),
               Self.hasAuthCredentials(req),
               !isUntrustedRelayHost,
               let rawLan = http.value(forHTTPHeaderField: "X-Antigravity-Lan-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
               !rawLan.isEmpty,
               Self.isValidAdvertisedLanURL(rawLan) {
                let profileId = context.profileId
                Task { @MainActor in
                    GatewayProfileStore.shared.updateLanURL(profileId: profileId, lanURL: rawLan)
                }
            }
        }
        return (data, response)
    }

    /// Downloads a file to a temporary URL, transparently handling E2EE relay encryption
    /// (`POST /api/v1/e2ee/rpc`) with `HTTP 426 e2ee_required` auto-recovery, Tailscale
    /// cleartext ATS bypass, streaming progress updates, and Swift Task cancellation.
    @concurrent
    public func download(
        request: URLRequest,
        allowE2EE: Bool? = nil,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)? = nil
    ) async throws -> (URL, HTTPURLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        if let url = req.url {
            if url.scheme?.lowercased() == "http" {
                let host = url.host ?? ""
                guard Self.isLocalOrPrivateHost(host) else {
                    throw URLError(.appTransportSecurityRequiresSecureConnection)
                }
            }
            if GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) {
                throw CancellationError()
            }
        }
        let isConfiguredOrigin = Self.isConfiguredGatewayOrigin(req.url)
        if isConfiguredOrigin && req.value(forHTTPHeaderField: "Accept-Language") == nil {
            req.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           let reqURL = req.url,
           !Self.isUnauthenticatedProbePath(reqURL.path),
           isConfiguredOrigin,
           req.value(forHTTPHeaderField: "Authorization") == nil {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let useE2EE = (allowE2EE ?? isConfiguredOrigin) && isConfiguredOrigin
        if (isConfiguredOrigin || Self.hasAuthCredentials(req)) && E2EECrypto.shared.requiresEncryption(url: req.url) {
            guard allowE2EE != false, E2EECrypto.shared.isReady else {
                throw E2EEError.missingCredentials
            }
            return try await downloadOverE2EE(req, reqEpoch: reqEpoch, onProgress: onProgress)
        }

        if Self.requiresCleartextATSBypass(req.url) {
            return try await downloadCleartextHTTP(request: req, reqEpoch: reqEpoch, onProgress: onProgress)
        }

        CloudflareAccessAuth.applyHeaders(to: &req)
        let (tempURL, httpResp) = try await downloadViaURLSession(req, onProgress: onProgress)
        // Auto-recover if a custom relay domain enforces E2EE with HTTP 426 Upgrade Required
        if useE2EE,
           httpResp.statusCode == 426,
           GatewayRuntimeState.shared.epoch == reqEpoch,
           E2EECrypto.shared.isReady,
           let host = req.url?.host,
           !Self.isLocalOrPrivateHost(host),
           req.url?.path.hasPrefix("/api/v1/e2ee/") != true {
            try? FileManager.default.removeItem(at: tempURL)
            E2EECrypto.shared.markHostRequiresE2EE(host)
            return try await downloadOverE2EE(req, reqEpoch: reqEpoch, onProgress: onProgress)
        }
        let errPreview: Data? = (200...299).contains(httpResp.statusCode) ? nil : Self.readBoundedFilePrefix(at: tempURL, maxBytes: 2048)
        let decorated = (decorateResponse(httpResp, url: req.url, data: errPreview, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch) as? HTTPURLResponse) ?? httpResp
        return (tempURL, decorated)
    }

    /// Reads at most `maxBytes` from a temporary file without loading large error responses into memory.
    public static func readBoundedFilePrefix(at url: URL, maxBytes: Int = 4096) -> Data? {
        guard maxBytes > 0, let handle = try? FileHandle(forReadingFrom: url) else {
            return nil
        }
        defer { try? handle.close() }
        return try? handle.read(upToCount: maxBytes)
    }

    @concurrent
    private func downloadOverE2EEOnce(
        _ req: URLRequest,
        reqEpoch: UInt64,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)?,
        retriedClockSkew: Bool = false
    ) async throws -> (fileURL: URL, response: HTTPURLResponse, outerStatus: Int) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch else {
            throw CancellationError()
        }
        let (rawOuterReq, deviceID, key) = try E2EECrypto.shared.wrapHTTPRequest(req)
        var outerReq = rawOuterReq
        CloudflareAccessAuth.applyHeaders(to: &outerReq)
        let (tempEncURL, outerHTTP) = try await downloadViaURLSession(outerReq, onProgress: onProgress)
        if outerHTTP.statusCode != 200 {
            let errPreview = Self.readBoundedFilePrefix(at: tempEncURL, maxBytes: 2048)
            if outerHTTP.statusCode == 401 && !retriedClockSkew && GatewayRuntimeState.shared.epoch == reqEpoch,
               let errData = errPreview,
               let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: 401, data: errData) {
                try? FileManager.default.removeItem(at: tempEncURL)
                E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
                return try await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress, retriedClockSkew: true)
            }
            let decorated = (decorateResponse(outerHTTP, url: originalURL, data: errPreview, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch) as? HTTPURLResponse) ?? outerHTTP
            return (tempEncURL, decorated, outerHTTP.statusCode)
        }
        if GatewayRuntimeState.shared.epoch == reqEpoch {
            E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: originalURL)
        }

        defer { try? FileManager.default.removeItem(at: tempEncURL) }
        try Task.checkCancellation()
        let encData = try Data(contentsOf: tempEncURL, options: .mappedIfSafe)
        let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
            encData: encData,
            originalURL: originalURL,
            deviceID: deviceID,
            key: key
        )
        try Task.checkCancellation()

        let plainTempURL = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        try innerData.write(to: plainTempURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        let decorated = (decorateResponse(innerResp, url: originalURL, trustedByE2EE: true, authenticatedRequest: true, requestEpoch: reqEpoch) as? HTTPURLResponse) ?? innerResp
        if (200...299).contains(decorated.statusCode), !innerData.isEmpty {
            let size = Int64(innerData.count)
            onProgress?(1.0, size, size)
        }
        return (plainTempURL, decorated, 200)
    }

    @concurrent
    private func downloadOverE2EE(
        _ req: URLRequest,
        reqEpoch: UInt64,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)?
    ) async throws -> (URL, HTTPURLResponse) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        var latest = try await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress)
        var transferredFile = false
        defer {
            if !transferredFile {
                try? FileManager.default.removeItem(at: latest.fileURL)
            }
        }
        guard latest.outerStatus != 200 else {
            transferredFile = true
            return (latest.fileURL, latest.response)
        }

        let errSnippet = Self.readBoundedFilePrefix(at: latest.fileURL, maxBytes: 4096) ?? Data()
        let classification = Self.isOuterRelayRetryableStatus(latest.outerStatus, data: errSnippet)
        guard classification.retryable, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
            transferredFile = true
            return (latest.fileURL, latest.response)
        }

        if latest.outerStatus != 503 && latest.outerStatus != 530 {
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                transferredFile = true
                return (latest.fileURL, latest.response)
            }
            if let attempt = try? await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress) {
                try? FileManager.default.removeItem(at: latest.fileURL)
                latest = attempt
                if latest.outerStatus == 200 {
                    transferredFile = true
                    return (latest.fileURL, latest.response)
                }
            }
        }

        if (latest.outerStatus == 503 || latest.outerStatus == 502 || latest.outerStatus == 530) && GatewayRuntimeState.shared.epoch == reqEpoch {
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase),
               let migrated = try? await downloadOverE2EEOnce(migratedReq, reqEpoch: reqEpoch, onProgress: onProgress) {
                try? FileManager.default.removeItem(at: latest.fileURL)
                latest = migrated
            } else if latest.outerStatus == 503 && GatewayRuntimeState.shared.epoch == reqEpoch {
                try await Task.sleep(nanoseconds: 800_000_000)
                if GatewayRuntimeState.shared.epoch == reqEpoch,
                   let healed = try? await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress) {
                    try? FileManager.default.removeItem(at: latest.fileURL)
                    latest = healed
                }
            }
        }

        transferredFile = true
        return (latest.fileURL, latest.response)
    }

    private func downloadViaURLSession(
        _ request: URLRequest,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)?
    ) async throws -> (URL, HTTPURLResponse) {
        try Task.checkCancellation()
        var effectiveRequest = request
        if effectiveRequest.timeoutInterval <= 0 {
            effectiveRequest.timeoutInterval = 60
        }
        let handler = FileDownloadTaskHandler(onProgress: onProgress)
        let hub = sharedDownloadSession

        let taskHolder = OSAllocatedUnfairLock<URLSessionDownloadTask?>(initialState: nil)
        let cancelledFlag = OSAllocatedUnfairLock(initialState: false)
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<(URL, HTTPURLResponse), Error>) in
                handler.setContinuation(continuation)
                if cancelledFlag.withLock({ $0 }) {
                    handler.cancel()
                    return
                }
                let task = hub.makeDownloadTask(with: effectiveRequest, handler: handler)
                taskHolder.withLock { $0 = task }
                if cancelledFlag.withLock({ $0 }) {
                    hub.unregister(taskIdentifier: task.taskIdentifier)
                    task.cancel()
                    handler.cancel()
                    return
                }
                task.resume()
            }
        } onCancel: {
            cancelledFlag.withLock { $0 = true }
            if let task = taskHolder.withLock({ $0 }) {
                hub.unregister(taskIdentifier: task.taskIdentifier)
                task.cancel()
            }
            handler.cancel()
        }
    }
    
    /// ATS blocks cleartext HTTP to Tailscale private hosts (NSAllowsLocalNetworking only exempts RFC1918/loopback/.local),
    /// and may also block RFC1918 cleartext over URLSession when routed through cellular PacketTunnel VPNs (e.g. Tailscale
    /// Subnet Router) or explicitly probed LAN routes on cellular.
    /// Only Tailscale virtual hosts and non-Wi-Fi RFC1918 hosts use NWConnection cleartext transport; public cleartext is rejected above.
    nonisolated public static func requiresCleartextATSBypass(_ url: URL?) -> Bool {
        guard let url, url.scheme?.lowercased() == "http" else { return false }
        let host = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if isTailscaleHost(host) {
            return true
        }
        return !NetworkStatus.shared.isWifi && isLanOnlyHost(host)
    }

    /// ATS also blocks cleartext `ws://` WebSocket connections over `URLSession` to Tailscale private hosts
    /// and potentially RFC1918 subnet-routed hosts on cellular.
    nonisolated public static func requiresCleartextWebSocketATSBypass(_ url: URL?) -> Bool {
        guard let url, let scheme = url.scheme?.lowercased(), scheme == "ws" || scheme == "http" else { return false }
        let host = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if isTailscaleHost(host) {
            return true
        }
        return !NetworkStatus.shared.isWifi && isLanOnlyHost(host)
    }

    /// Fetches data with `URLCache.shared` support while routing Tailscale cleartext HTTP and
    /// Cloudflare Anycast HTTPS through `NetworkTransport` so image/media loaders never fail ATS.
    @concurrent
    public func fetchCachedData(for request: URLRequest) async throws -> (Data, URLResponse) {
        if request.cachePolicy == .returnCacheDataElseLoad || request.cachePolicy == .returnCacheDataDontLoad {
            if let cached = URLCache.shared.cachedResponse(for: request) {
                return (cached.data, cached.response)
            }
            if request.cachePolicy == .returnCacheDataDontLoad {
                throw URLError(.resourceUnavailable)
            }
        }
        let bypassedURLSession = Self.requiresCleartextATSBypass(request.url) ||
            (request.url?.scheme?.lowercased() == "https" &&
             CloudflareAnycastAccelerator.isCloudflareTunnelHost(request.url?.host ?? "") &&
             CloudflareAnycastAccelerator.verifiedPrimaryIP != nil)
        let (data, response) = try await send(request: request)
        if bypassedURLSession,
           request.cachePolicy != .reloadIgnoringLocalCacheData,
           let http = response as? HTTPURLResponse,
           (200..<300).contains(http.statusCode) {
            URLCache.shared.storeCachedResponse(CachedURLResponse(response: response, data: data), for: request)
        }
        return (data, response)
    }
    
    // MARK: - Accelerated Connection Pool
    
    internal actor AcceleratedConnectionPool {
        static let shared = AcceleratedConnectionPool()
        
        struct Entry {
            let connection: NWConnection
            let host: String
            let lastUsed: Date
        }
        
        /// Idle keep-alive connections per "\(scheme):\(ip):\(port)", most recently used last. HTTP/1.1
        /// carries one request at a time per connection, so concurrent requests (list, quotas, status and
        /// messages on launch) each need their own; keeping several avoids a fresh TCP(+TLS) handshake.
        private var pool: [String: [Entry]] = [:]
        private static let maxIdlePerKey = 4
        private static let idleTimeout: TimeInterval = 15.0

        func acquire(
            ip: String,
            host: String,
            port: NWEndpoint.Port,
            parameters: NWParameters,
            scheme: String = "https"
        ) -> (NWConnection, Bool) {
            let key = "\(scheme):\(ip):\(port.rawValue)"
            var idle = pool[key] ?? []
            var reusable: NWConnection?
            while reusable == nil, let entry = idle.popLast() {
                if entry.connection.state == .ready &&
                   entry.host == host &&
                   Date().timeIntervalSince(entry.lastUsed) < Self.idleTimeout {
                    reusable = entry.connection
                } else {
                    entry.connection.cancel()
                }
            }
            pool[key] = idle.isEmpty ? nil : idle
            if let reusable {
                return (reusable, true)
            }
            let conn = NWConnection(host: NWEndpoint.Host(ip), port: port, using: parameters)
            return (conn, false)
        }

        func release(
            connection: NWConnection,
            ip: String,
            host: String,
            port: NWEndpoint.Port,
            canReuse: Bool,
            scheme: String = "https"
        ) {
            let key = "\(scheme):\(ip):\(port.rawValue)"
            guard canReuse && connection.state == .ready else {
                connection.cancel()
                return
            }
            var idle = pool[key] ?? []
            idle.append(Entry(connection: connection, host: host, lastUsed: Date()))
            while idle.count > Self.maxIdlePerKey {
                idle.removeFirst().connection.cancel()
            }
            pool[key] = idle
        }

        func evict(ip: String, scheme: String? = nil) {
            for key in Array(pool.keys) {
                let matches: Bool
                if let scheme {
                    matches = key.hasPrefix("\(scheme):\(ip):")
                } else {
                    matches = key.contains(":\(ip):")
                }
                if matches, let entries = pool.removeValue(forKey: key) {
                    for entry in entries {
                        entry.connection.cancel()
                    }
                }
            }
        }

        func evictAll() {
            for (_, entries) in pool {
                for entry in entries {
                    entry.connection.cancel()
                }
            }
            pool.removeAll()
        }
    }
    
    private func sendCloudflareAcceleratedHTTPS(_ request: URLRequest, anycastIP: String) async throws -> (Data, URLResponse) {
        guard let url = request.url else {
            throw URLError(.badURL)
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty else {
            throw URLError(.badURL)
        }
        
        let tlsOptions = NWProtocolTLS.Options()
        sec_protocol_options_set_tls_server_name(tlsOptions.securityProtocolOptions, bareHost)
        let parameters = NWParameters(tls: tlsOptions)
        
        guard let portNum = UInt16(exactly: url.port ?? 443),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.badURL)
        }
        
        for attempt in 0..<2 {
            let (connection, isReused) = await AcceleratedConnectionPool.shared.acquire(
                ip: anycastIP, host: bareHost, port: port, parameters: parameters
            )
            
            if !isReused {
                do {
                    try await Self.waitUntilReady(connection, timeout: request.timeoutInterval > 0 ? min(request.timeoutInterval, 5) : 5)
                } catch {
                    connection.cancel()
                    throw error
                }
            }
            
            let isHead = (request.httpMethod?.uppercased() == "HEAD")
            let payload = HTTP11Codec.buildRequest(request, url: url, bareHost: bareHost, keepAlive: !isHead)
            var canReuse = false
            var requestDispatched = false
            do {
                try await Self.sendAll(connection, payload)
                requestDispatched = true
                let (raw, mustClose) = try await Self.receiveHTTPMessage(
                    connection,
                    timeout: request.timeoutInterval > 0 ? max(request.timeoutInterval, 30) : 30,
                    expectNoBody: isHead
                )
                let (data, response) = try HTTP11Codec.parseResponse(raw, url: url, expectNoBody: isHead)
                
                if isHead || mustClose {
                    canReuse = false
                } else if let http = response as? HTTPURLResponse,
                   let connHeader = http.value(forHTTPHeaderField: "Connection"),
                   connHeader.lowercased().contains("close") {
                    canReuse = false
                } else {
                    canReuse = true
                }
                
                await AcceleratedConnectionPool.shared.release(
                    connection: connection, ip: anycastIP, host: bareHost, port: port, canReuse: canReuse
                )
                return (data, response)
            } catch {
                connection.cancel()
                let isTimedOut = (error as? URLError)?.code == .timedOut
                let isCancelled = (error is CancellationError) || (error as? URLError)?.code == .cancelled
                if isCancelled {
                    throw error
                }
                if requestDispatched {
                    throw AnycastDispatchError.failedAfterDispatch(error)
                }
                if isReused && attempt == 0 && !isTimedOut {
                    continue
                }
                throw error
            }
        }
        
        throw URLError(.cannotConnectToHost)
    }

    /// Streams a file upload over cleartext HTTP via `NWConnection` (for Tailscale ATS bypass),
    /// reporting chunk-level upload progress (0...0.95) without buffering the entire file in memory.
    @concurrent
    public func uploadCleartextHTTP(
        request: URLRequest,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        guard let url = req.url else {
            throw URLError(.badURL)
        }
        guard !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) else {
            throw CancellationError()
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty,
              Self.isLocalOrPrivateHost(bareHost),
              let portNum = UInt16(exactly: url.port ?? 80),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.appTransportSecurityRequiresSecureConnection)
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           Self.isConfiguredGatewayOrigin(url),
           !Self.isUnauthenticatedProbePath(url.path),
           req.value(forHTTPHeaderField: "Authorization") == nil {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let connection = NWConnection(host: NWEndpoint.Host(bareHost), port: port, using: .tcp)
        try await Self.waitUntilReady(connection, timeout: req.timeoutInterval > 0 ? min(req.timeoutInterval, 15) : 15)
        defer { connection.cancel() }

        let (data, response) = try await Self.streamFileUpload(
            connection: connection,
            request: req,
            url: url,
            bareHost: bareHost,
            fileURL: fileURL,
            onProgress: onProgress
        )
        return (data, decorateResponse(response, url: req.url, forcedCellular: isCellular, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
    }

    /// Streams a file upload over HTTPS via Cloudflare Anycast acceleration (`NWConnection` + TLS + SNI),
    /// reporting 32 KB chunk-level upload progress (0...0.95) without URLSession's 1–2 MB chunk buffering.
    @concurrent
    public func uploadCloudflareAcceleratedHTTPS(
        request: URLRequest,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        guard let url = req.url, url.scheme?.lowercased() == "https" else {
            throw URLError(.badURL)
        }
        guard !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) else {
            throw CancellationError()
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty else {
            throw URLError(.badURL)
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           Self.isConfiguredGatewayOrigin(url),
           !Self.isUnauthenticatedProbePath(url.path),
           req.value(forHTTPHeaderField: "Authorization") == nil {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let tlsOptions = NWProtocolTLS.Options()
        sec_protocol_options_set_tls_server_name(tlsOptions.securityProtocolOptions, bareHost)
        let parameters = NWParameters(tls: tlsOptions)

        guard let anycastIP = CloudflareAnycastAccelerator.verifiedPrimaryIP else {
            throw URLError(.cannotFindHost)
        }
        guard let portNum = UInt16(exactly: url.port ?? 443),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.badURL)
        }

        let connection = NWConnection(host: NWEndpoint.Host(anycastIP), port: port, using: parameters)
        try await Self.waitUntilReady(connection, timeout: req.timeoutInterval > 0 ? min(req.timeoutInterval, 10) : 10)
        defer { connection.cancel() }

        let (data, response) = try await Self.streamFileUpload(
            connection: connection,
            request: req,
            url: url,
            bareHost: bareHost,
            fileURL: fileURL,
            onProgress: onProgress
        )
        if let http = response as? HTTPURLResponse,
           http.statusCode == 403,
           CloudflareAnycastAccelerator.isError1034Body(data) {
            CloudflareAnycastAccelerator.shared.reportEdgeRestricted(ip: anycastIP)
            throw URLError(.cannotConnectToHost)
        }
        return (data, decorateResponse(response, url: req.url, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
    }

    @concurrent
    private static func streamFileUpload(
        connection: NWConnection,
        request: URLRequest,
        url: URL,
        bareHost: String,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)?
    ) async throws -> (Data, URLResponse) {
        let handle = try FileHandle(forReadingFrom: fileURL)
        defer { try? handle.close() }
        let totalBytes = Int64(try handle.seekToEnd())
        try handle.seek(toOffset: 0)

        let head = HTTP11Codec.buildRequestHead(request, url: url, bareHost: bareHost, keepAlive: false, contentLength: totalBytes)
        try await sendAll(connection, head)

        let chunkSize = 32 * 1024
        var totalSent: Int64 = 0
        var lastPercent = -1
        while true {
            try Task.checkCancellation()
            guard let chunk = try handle.read(upToCount: chunkSize), !chunk.isEmpty else {
                break
            }
            try await sendAll(connection, chunk)
            totalSent += Int64(chunk.count)
            if totalBytes > 0 {
                // Cap streaming progress at 0.95 until the gateway finishes persisting and returns 200 OK.
                let rawProgress = max(0, min(1, Double(totalSent) / Double(totalBytes)))
                let scaled = min(0.95, rawProgress * 0.95)
                let percent = Int((scaled * 100).rounded(.down))
                if percent > lastPercent {
                    lastPercent = percent
                    onProgress?(scaled)
                }
            }
        }

        let (raw, _) = try await receiveHTTPMessage(connection, timeout: request.timeoutInterval > 0 ? max(request.timeoutInterval, 60) : 60)
        return try HTTP11Codec.parseResponse(raw, url: url)
    }

    /// Streams a file download over cleartext HTTP via `NWConnection` (for Tailscale ATS bypass),
    /// writing incoming chunks directly to a temporary file on disk and reporting throttled progress
    /// without buffering large files in memory.
    @concurrent
    public func downloadCleartextHTTP(
        request: URLRequest,
        reqEpoch: UInt64? = nil,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)? = nil
    ) async throws -> (URL, HTTPURLResponse) {
        let effectiveEpoch = reqEpoch ?? GatewayRuntimeState.shared.epoch
        var req = request
        guard let url = req.url else {
            throw URLError(.badURL)
        }
        guard !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) else {
            throw CancellationError()
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty,
              Self.isLocalOrPrivateHost(bareHost),
              let portNum = UInt16(exactly: url.port ?? 80),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.appTransportSecurityRequiresSecureConnection)
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           Self.isConfiguredGatewayOrigin(url),
           !Self.isUnauthenticatedProbePath(url.path),
           req.value(forHTTPHeaderField: "Authorization") == nil {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        // Request uncompressed bytes so `http.ServeContent` preserves exact `Content-Length` and streams directly to disk.
        if req.value(forHTTPHeaderField: "Accept-Encoding") == nil {
            req.setValue("identity", forHTTPHeaderField: "Accept-Encoding")
        }

        let connection = NWConnection(host: NWEndpoint.Host(bareHost), port: port, using: .tcp)
        try await Self.waitUntilReady(connection, timeout: req.timeoutInterval > 0 ? min(req.timeoutInterval, 15) : 15)
        defer { connection.cancel() }

        let payload = HTTP11Codec.buildRequest(req, url: url, bareHost: bareHost, keepAlive: false)
        try await Self.sendAll(connection, payload)

        let headerTerminator = Data("\r\n\r\n".utf8)
        let chunkIdleTimeout: TimeInterval = req.timeoutInterval > 0 ? min(max(req.timeoutInterval, 15), 60) : 30
        var headerBuffer = Data()
        let parsedHeader: HTTP11Codec.ParsedResponseHeader
        let initialBody: Data
        var interimHeaderCount = 0
        while true {
            let headerEnd: Range<Data.Index>
            while true {
                if let found = headerBuffer.range(of: headerTerminator) {
                    headerEnd = found
                    break
                }
                if headerBuffer.count > 65_536 {
                    throw URLError(.cannotParseResponse)
                }
                try Task.checkCancellation()
                let chunk = try await Self.receiveChunk(connection, timeout: chunkIdleTimeout)
                if chunk.isEmpty {
                    throw URLError(.networkConnectionLost)
                }
                headerBuffer.append(chunk)
            }
            let candidateHeader = try HTTP11Codec.parseResponseHeader(headerBuffer.subdata(in: 0..<headerEnd.lowerBound))
            let remainder = Data(headerBuffer[headerEnd.upperBound...])
            if (100...199).contains(candidateHeader.statusCode) && candidateHeader.statusCode != 101 {
                interimHeaderCount += 1
                guard interimHeaderCount <= 4 else {
                    throw URLError(.cannotParseResponse)
                }
                headerBuffer = remainder
                continue
            }
            parsedHeader = candidateHeader
            initialBody = remainder
            break
        }

        let tempFile = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        guard FileManager.default.createFile(
            atPath: tempFile.path,
            contents: nil,
            attributes: [.protectionKey: FileProtectionType.completeUntilFirstUserAuthentication]
        ) else {
            throw URLError(.cannotCreateFile)
        }
        var succeeded = false
        defer {
            if !succeeded {
                try? FileManager.default.removeItem(at: tempFile)
            }
        }

        let handle = try FileHandle(forWritingTo: tempFile)
        var handleClosed = false
        defer {
            if !handleClosed {
                try? handle.close()
            }
        }

        let expectedTotal: Int64 = {
            if case .length(let len) = parsedHeader.framing, !parsedHeader.isGzip {
                return len
            }
            return -1
        }()

        var written: Int64 = 0
        var lastReportedBytes: Int64 = 0
        var lastReportedTime: CFAbsoluteTime = 0

        let writeSlice: (Data) throws -> Void = { slice in
            guard !slice.isEmpty else { return }
            try handle.write(contentsOf: slice)
            written += Int64(slice.count)
            guard let onProgress, (200...299).contains(parsedHeader.statusCode) else { return }
            let now = CFAbsoluteTimeGetCurrent()
            let isCompleted = expectedTotal > 0 && written >= expectedTotal
            let shouldReport = isCompleted
                || lastReportedBytes == 0
                || (now - lastReportedTime) >= 0.05
                || (written - lastReportedBytes) >= 262_144
            if shouldReport {
                lastReportedBytes = written
                lastReportedTime = now
                let progress = expectedTotal > 0 ? max(0, min(1.0, Double(written) / Double(expectedTotal))) : 0.0
                onProgress(progress, written, expectedTotal)
            }
        }

        switch parsedHeader.framing {
        case .length(let contentLength):
            if contentLength > 0 && !initialBody.isEmpty {
                let take = Int(min(contentLength, Int64(initialBody.count)))
                try writeSlice(Data(initialBody.prefix(take)))
            }
            while written < contentLength {
                try Task.checkCancellation()
                let chunk = try await Self.receiveChunk(connection, timeout: chunkIdleTimeout)
                if chunk.isEmpty {
                    throw URLError(.networkConnectionLost)
                }
                let remaining = contentLength - written
                let take = Int(min(remaining, Int64(chunk.count)))
                try writeSlice(Data(chunk.prefix(take)))
            }
        case .chunked:
            var decoder = HTTP11Codec.ChunkedStreamDecoder()
            if !initialBody.isEmpty {
                try decoder.feed(initialBody, write: writeSlice)
            }
            while !decoder.isDone {
                try Task.checkCancellation()
                let chunk = try await Self.receiveChunk(connection, timeout: chunkIdleTimeout)
                if chunk.isEmpty {
                    throw URLError(.networkConnectionLost)
                }
                try decoder.feed(chunk, write: writeSlice)
            }
        case .untilClose:
            if !initialBody.isEmpty {
                try writeSlice(initialBody)
            }
            while true {
                try Task.checkCancellation()
                let chunk = try await Self.receiveChunk(connection, timeout: chunkIdleTimeout)
                if chunk.isEmpty {
                    break
                }
                try writeSlice(chunk)
            }
        }

        try handle.close()
        handleClosed = true

        if parsedHeader.isGzip && written > 0 {
            let raw = try Data(contentsOf: tempFile)
            guard let inflated = HTTP11Codec.gunzip(raw) else {
                throw URLError(.cannotDecodeContentData)
            }
            try inflated.write(to: tempFile, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            written = Int64(inflated.count)
        }

        if (200...299).contains(parsedHeader.statusCode) {
            if expectedTotal > 0 {
                onProgress?(1.0, expectedTotal, expectedTotal)
            } else if written > 0 {
                onProgress?(1.0, written, written)
            }
        }

        guard let rawResp = HTTP11Codec.makeHTTPResponse(url: url, header: parsedHeader, decodedContentLength: written),
              let httpResp = decorateResponse(rawResp, url: req.url, forcedCellular: isCellular, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: effectiveEpoch) as? HTTPURLResponse else {
            throw URLError(.badServerResponse)
        }

        succeeded = true
        return (tempFile, httpResp)
    }

    private func sendCleartextHTTP(_ request: URLRequest) async throws -> (Data, URLResponse) {
        guard let url = request.url else {
            throw URLError(.badURL)
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty,
              Self.isLocalOrPrivateHost(bareHost),
              let portNum = UInt16(exactly: url.port ?? 80),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.appTransportSecurityRequiresSecureConnection)
        }

        let isHead = (request.httpMethod ?? "GET").uppercased() == "HEAD"
        let connectTimeout = request.timeoutInterval > 0 ? min(request.timeoutInterval, 15) : 8
        let responseTimeout = request.timeoutInterval > 0 ? max(request.timeoutInterval, 30) : 30

        for attempt in 0..<2 {
            // Reuse idle keep-alive sockets on attempt 0; on retry (or HEAD), open a guaranteed-fresh socket.
            let (connection, isReused): (NWConnection, Bool)
            if attempt == 0 && !isHead {
                (connection, isReused) = await AcceleratedConnectionPool.shared.acquire(
                    ip: bareHost, host: bareHost, port: port, parameters: .tcp, scheme: "http"
                )
            } else {
                connection = NWConnection(host: NWEndpoint.Host(bareHost), port: port, using: .tcp)
                isReused = false
            }

            if !isReused {
                do {
                    try await Self.waitUntilReady(connection, timeout: connectTimeout)
                } catch {
                    connection.cancel()
                    throw error
                }
            }

            let payload = HTTP11Codec.buildRequest(request, url: url, bareHost: bareHost, keepAlive: !isHead)
            var requestDispatched = false
            do {
                try await Self.sendAll(connection, payload)
                requestDispatched = true
                let (raw, mustClose) = try await Self.receiveHTTPMessage(
                    connection,
                    timeout: responseTimeout,
                    expectNoBody: isHead
                )
                let (data, response) = try HTTP11Codec.parseResponse(raw, url: url, expectNoBody: isHead)

                let canReuse: Bool
                if isHead || mustClose {
                    canReuse = false
                } else if let http = response as? HTTPURLResponse,
                          let connHeader = http.value(forHTTPHeaderField: "Connection"),
                          connHeader.lowercased().contains("close") {
                    canReuse = false
                } else {
                    canReuse = true
                }

                await AcceleratedConnectionPool.shared.release(
                    connection: connection,
                    ip: bareHost,
                    host: bareHost,
                    port: port,
                    canReuse: canReuse,
                    scheme: "http"
                )
                return (data, response)
            } catch {
                connection.cancel()
                let isTimedOut = (error as? URLError)?.code == .timedOut
                let isCancelled = (error is CancellationError) || (error as? URLError)?.code == .cancelled
                if isCancelled {
                    throw error
                }
                if isReused && attempt == 0 && !isTimedOut && (!requestDispatched || Self.isIdempotentForTransientRetry(request)) {
                    // Evict sibling idle sockets to the same peer that may have aged out together.
                    await AcceleratedConnectionPool.shared.evict(ip: bareHost, scheme: "http")
                    continue
                }
                throw error
            }
        }

        throw URLError(.cannotConnectToHost)
    }

    private struct TimerGateState: @unchecked Sendable {
        var finished = false
        var timeoutWorkItem: DispatchWorkItem?
        var onTimeout: (() -> Void)?
    }

    private static func waitUntilReady(_ connection: NWConnection, timeout: TimeInterval) async throws {
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
                let gate = OSAllocatedUnfairLock(initialState: TimerGateState())
                @Sendable func complete(_ result: Result<Void, Error>) {
                    let (go, workItem) = gate.withLock { st -> (Bool, DispatchWorkItem?) in
                        if st.finished { return (false, nil) }
                        st.finished = true
                        let item = st.timeoutWorkItem
                        st.timeoutWorkItem = nil
                        st.onTimeout = nil
                        return (true, item)
                    }
                    guard go else { return }
                    workItem?.cancel()
                    connection.stateUpdateHandler = nil
                    cont.resume(with: result)
                }

                connection.stateUpdateHandler = { state in
                    switch state {
                    case .ready:
                        complete(.success(()))
                    case .failed(let err):
                        complete(.failure(err))
                    case .cancelled:
                        complete(.failure(URLError(.cancelled)))
                    default:
                        break
                    }
                }
                connection.start(queue: DispatchQueue.global(qos: .userInitiated))

                let workItem = DispatchWorkItem {
                    let action = gate.withLock { st -> (() -> Void)? in
                        if st.finished { return nil }
                        st.finished = true
                        st.timeoutWorkItem = nil
                        let cb = st.onTimeout
                        st.onTimeout = nil
                        return cb
                    }
                    action?()
                }
                let shouldSchedule = gate.withLock { st -> Bool in
                    if st.finished { return false }
                    st.timeoutWorkItem = workItem
                    st.onTimeout = {
                        connection.stateUpdateHandler = nil
                        connection.cancel()
                        cont.resume(throwing: URLError(.timedOut))
                    }
                    return true
                }
                if shouldSchedule {
                    DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + timeout, execute: workItem)
                }
            }
        } onCancel: {
            connection.cancel()
        }
    }
    
    private static func sendAll(_ connection: NWConnection, _ data: Data, timeout: TimeInterval = 30) async throws {
        try Task.checkCancellation()
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
                let gate = OSAllocatedUnfairLock(initialState: TimerGateState())
                @Sendable func complete(_ result: Result<Void, Error>) {
                    let (go, workItem) = gate.withLock { st -> (Bool, DispatchWorkItem?) in
                        if st.finished { return (false, nil) }
                        st.finished = true
                        let item = st.timeoutWorkItem
                        st.timeoutWorkItem = nil
                        st.onTimeout = nil
                        return (true, item)
                    }
                    guard go else { return }
                    workItem?.cancel()
                    cont.resume(with: result)
                }

                connection.send(content: data, completion: .contentProcessed { error in
                    if let error {
                        complete(.failure(error))
                    } else {
                        complete(.success(()))
                    }
                })

                let workItem = DispatchWorkItem {
                    let action = gate.withLock { st -> (() -> Void)? in
                        if st.finished { return nil }
                        st.finished = true
                        st.timeoutWorkItem = nil
                        let cb = st.onTimeout
                        st.onTimeout = nil
                        return cb
                    }
                    action?()
                }
                let shouldSchedule = gate.withLock { st -> Bool in
                    if st.finished { return false }
                    st.timeoutWorkItem = workItem
                    st.onTimeout = {
                        connection.cancel()
                        cont.resume(throwing: URLError(.timedOut))
                    }
                    return true
                }
                if shouldSchedule {
                    DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + max(5, timeout), execute: workItem)
                }
            }
        } onCancel: {
            connection.cancel()
        }
    }
    
    private static let maxRawResponseBytes = 64 * 1024 * 1024

    private static func receiveChunk(_ connection: NWConnection, timeout: TimeInterval) async throws -> Data {
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Data, Error>) in
                let gate = OSAllocatedUnfairLock(initialState: TimerGateState())
                @Sendable func complete(_ result: Result<Data, Error>) {
                    let (go, workItem) = gate.withLock { st -> (Bool, DispatchWorkItem?) in
                        if st.finished { return (false, nil) }
                        st.finished = true
                        let item = st.timeoutWorkItem
                        st.timeoutWorkItem = nil
                        st.onTimeout = nil
                        return (true, item)
                    }
                    guard go else { return }
                    workItem?.cancel()
                    cont.resume(with: result)
                }

                connection.receive(minimumIncompleteLength: 1, maximumLength: 64 * 1024) { content, _, _, error in
                    if let error {
                        complete(.failure(error))
                    } else {
                        complete(.success(content ?? Data()))
                    }
                }

                let workItem = DispatchWorkItem {
                    let action = gate.withLock { st -> (() -> Void)? in
                        if st.finished { return nil }
                        st.finished = true
                        st.timeoutWorkItem = nil
                        let cb = st.onTimeout
                        st.onTimeout = nil
                        return cb
                    }
                    action?()
                }
                let shouldSchedule = gate.withLock { st -> Bool in
                    if st.finished { return false }
                    st.timeoutWorkItem = workItem
                    st.onTimeout = {
                        connection.cancel()
                        cont.resume(throwing: URLError(.timedOut))
                    }
                    return true
                }
                if shouldSchedule {
                    DispatchQueue.global(qos: .userInitiated).asyncAfter(deadline: .now() + timeout, execute: workItem)
                }
            }
        } onCancel: {
            connection.cancel()
        }
    }

    private static func receiveHTTPMessage(
        _ connection: NWConnection,
        timeout: TimeInterval = 30,
        expectNoBody: Bool = false
    ) async throws -> (Data, Bool) {
        var accumulator = HTTP11Codec.ResponseAccumulator(expectNoBody: expectNoBody)
        let deadline = Date().addingTimeInterval(timeout)
        while true {
            let remaining = deadline.timeIntervalSinceNow
            if remaining <= 0 {
                connection.cancel()
                throw URLError(.timedOut)
            }
            // Before the first response byte arrives, allow waiting up to the full remaining request
            // deadline (e.g. 180s for video/media SendUserCascadeMessage). Once response bytes start
            // arriving, enforce a 30s per-chunk idle timeout to detect stalled sockets promptly.
            let chunkTimeout = accumulator.buffer.isEmpty ? remaining : min(remaining, 30)
            let chunk = try await receiveChunk(connection, timeout: chunkTimeout)
            if accumulator.buffer.count + chunk.count > maxRawResponseBytes {
                connection.cancel()
                throw URLError(.dataLengthExceedsMaximum)
            }
            if accumulator.append(chunk) {
                if accumulator.hasMalformedHeader {
                    connection.cancel()
                    throw URLError(.cannotParseResponse)
                }
                return (
                    accumulator.buffer,
                    accumulator.isUntilClose || accumulator.hasTrailingBytes || accumulator.mustCloseConnection
                )
            }
            if chunk.isEmpty {
                if accumulator.buffer.isEmpty {
                    throw URLError(.networkConnectionLost)
                }
                return (accumulator.buffer, true)
            }
        }
    }
}

// MARK: - Redirect Guard & Shared File Download Session

private nonisolated final class TransportRedirectGuardDelegate: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        let allowed = NetworkTransport.validateRedirect(
            originalRequest: task.originalRequest ?? task.currentRequest,
            currentResponse: response,
            newRequest: request
        )
        completionHandler(allowed)
    }
}

private nonisolated final class SharedFileDownloadSession: NSObject, URLSessionDownloadDelegate, @unchecked Sendable {
    private let handlersLock = OSAllocatedUnfairLock(initialState: [Int: FileDownloadTaskHandler]())
    private let sessionLock = OSAllocatedUnfairLock<URLSession?>(initialState: nil)

    override init() {
        super.init()
        // A plain reusable session: background sessions are scheduled by nsurlsessiond out of process,
        // which adds start-up latency to user-awaited preview downloads; reusing one session keeps
        // HTTP/2 & TLS session tickets warm across consecutive media/file downloads.
        let config = URLSessionConfiguration.default
        config.urlCache = nil
        config.requestCachePolicy = .reloadIgnoringLocalCacheData
        config.timeoutIntervalForRequest = 120
        config.timeoutIntervalForResource = 900
        config.httpShouldSetCookies = false
        config.httpCookieAcceptPolicy = .never
        config.httpCookieStorage = nil
        config.protocolClasses = [DemoURLProtocol.self] + (config.protocolClasses ?? [])
        let created = URLSession(configuration: config, delegate: self, delegateQueue: nil)
        sessionLock.withLock { $0 = created }
    }

    private var session: URLSession {
        sessionLock.withLock { $0! }
    }

    func makeDownloadTask(with request: URLRequest, handler: FileDownloadTaskHandler) -> URLSessionDownloadTask {
        let task = session.downloadTask(with: request)
        handlersLock.withLock { map in
            map[task.taskIdentifier] = handler
        }
        return task
    }

    func unregister(taskIdentifier: Int) {
        handlersLock.withLock { map in
            _ = map.removeValue(forKey: taskIdentifier)
        }
    }

    func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask, didWriteData bytesWritten: Int64, totalBytesWritten: Int64, totalBytesExpectedToWrite: Int64) {
        let handler = handlersLock.withLock { $0[downloadTask.taskIdentifier] }
        handler?.handleWriteData(
            downloadTask: downloadTask,
            bytesWritten: bytesWritten,
            totalBytesWritten: totalBytesWritten,
            totalBytesExpectedToWrite: totalBytesExpectedToWrite
        )
    }

    func urlSession(_ session: URLSession, downloadTask: URLSessionDownloadTask, didFinishDownloadingTo location: URL) {
        let handler = handlersLock.withLock { $0[downloadTask.taskIdentifier] }
        handler?.handleDidFinishDownloading(downloadTask: downloadTask, location: location)
    }

    func urlSession(
        _ session: URLSession,
        task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse,
        newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        let allowed = NetworkTransport.validateRedirect(
            originalRequest: task.originalRequest ?? task.currentRequest,
            currentResponse: response,
            newRequest: request
        )
        completionHandler(allowed)
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        let handler = handlersLock.withLock { $0.removeValue(forKey: task.taskIdentifier) }
        handler?.handleDidComplete(task: task, error: error)
    }
}

private nonisolated final class FileDownloadTaskHandler: @unchecked Sendable {
    let onProgress: (@Sendable (Double, Int64, Int64) -> Void)?
    private let lock = NSLock()
    private var continuation: CheckedContinuation<(URL, HTTPURLResponse), Error>?
    private var pendingResult: Result<(URL, HTTPURLResponse), Error>?
    private var isFinished: Bool = false
    private var lastReportedBytes: Int64 = 0
    private var lastReportedTime: CFAbsoluteTime = 0

    init(onProgress: (@Sendable (Double, Int64, Int64) -> Void)?) {
        self.onProgress = onProgress
    }

    func setContinuation(_ cont: CheckedContinuation<(URL, HTTPURLResponse), Error>) {
        let immediate: Result<(URL, HTTPURLResponse), Error>?
        lock.lock()
        if let pending = pendingResult {
            pendingResult = nil
            immediate = pending
        } else if isFinished {
            immediate = .failure(CancellationError())
        } else {
            continuation = cont
            immediate = nil
        }
        lock.unlock()
        if let immediate {
            cont.resume(with: immediate)
        }
    }

    func cancel() {
        finish(with: .failure(CancellationError()))
    }

    @discardableResult
    private func finish(with result: Result<(URL, HTTPURLResponse), Error>) -> Bool {
        let cont: CheckedContinuation<(URL, HTTPURLResponse), Error>?
        var accepted = false
        lock.lock()
        if !isFinished {
            isFinished = true
            if let c = continuation {
                continuation = nil
                cont = c
                accepted = true
            } else {
                pendingResult = result
                cont = nil
                accepted = true
            }
        } else {
            cont = nil
        }
        lock.unlock()
        cont?.resume(with: result)
        return accepted
    }

    func handleWriteData(downloadTask: URLSessionDownloadTask, bytesWritten: Int64, totalBytesWritten: Int64, totalBytesExpectedToWrite: Int64) {
        guard let onProgress = onProgress else { return }
        if let httpResp = downloadTask.response as? HTTPURLResponse,
           !(200...299).contains(httpResp.statusCode) {
            return
        }
        let now = CFAbsoluteTimeGetCurrent()

        lock.lock()
        // 严格保证单调递增，丢弃网络乱序或重置导致的倒退包
        if totalBytesWritten < lastReportedBytes && totalBytesWritten > 0 {
            lock.unlock()
            return
        }

        let isCompleted = totalBytesExpectedToWrite > 0 && totalBytesWritten >= totalBytesExpectedToWrite
        let timeElapsed = now - lastReportedTime
        let bytesDelta = totalBytesWritten - lastReportedBytes

        // 节流策略：首包、尾包(完成)、间隔超50ms、或增量超256KB时上报，避免主线程状态风暴
        let shouldReport = isCompleted || lastReportedBytes == 0 || timeElapsed >= 0.05 || bytesDelta >= 262_144
        if shouldReport {
            lastReportedBytes = totalBytesWritten
            lastReportedTime = now
            lock.unlock()

            let progress = totalBytesExpectedToWrite > 0 ? max(0, min(1.0, Double(totalBytesWritten) / Double(totalBytesExpectedToWrite))) : 0.0
            onProgress(progress, totalBytesWritten, totalBytesExpectedToWrite)
        } else {
            lock.unlock()
        }
    }

    func handleDidFinishDownloading(downloadTask: URLSessionDownloadTask, location: URL) {
        guard let httpResp = downloadTask.response as? HTTPURLResponse else {
            finish(with: .failure(URLError(.badServerResponse)))
            return
        }
        if (200...299).contains(httpResp.statusCode) {
            let total = downloadTask.countOfBytesExpectedToReceive
            let written = downloadTask.countOfBytesReceived
            if total > 0 {
                onProgress?(1.0, total, total)
            } else if written > 0 {
                onProgress?(1.0, written, written)
            }
        }
        let tempFile = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        do {
            try FileManager.default.moveItem(at: location, to: tempFile)
            if !finish(with: .success((tempFile, httpResp))) {
                try? FileManager.default.removeItem(at: tempFile)
            }
        } catch {
            finish(with: .failure(error))
        }
    }

    func handleDidComplete(task: URLSessionTask, error: Error?) {
        if let error = error {
            finish(with: .failure(error))
        } else if let httpResp = task.response as? HTTPURLResponse,
                  httpResp.statusCode == 304 || (300...399).contains(httpResp.statusCode) {
            let tempFile = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
            FileManager.default.createFile(atPath: tempFile.path, contents: nil)
            if !finish(with: .success((tempFile, httpResp))) {
                try? FileManager.default.removeItem(at: tempFile)
            }
        } else {
            finish(with: .failure(URLError(.unknown)))
        }
    }
}

typealias AcceleratedConnectionPool = NetworkTransport.AcceleratedConnectionPool
