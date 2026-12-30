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
    
    enum AnycastDispatchError: Error {
        case failedAfterDispatch(any Error)
    }

    /// Routes requests with an explicit timeout > 15s (e.g. 20s/25s/30s/90s/120s) to
    /// `extendedTimeoutSession` so `fallbackSession`'s 15s `timeoutIntervalForRequest` cap
    /// never truncates them, while preserving `fallbackSession`'s 15s default for callers
    /// that leave `URLRequest.timeoutInterval` at Foundation's unset default of 60s.
    internal static func shouldUseExtendedTimeoutSession(timeoutInterval: TimeInterval) -> Bool {
        timeoutInterval > 15 && timeoutInterval != 60
    }

    let redirectGuardDelegate = TransportRedirectGuardDelegate()
    let fallbackSession: URLSession
    let extendedTimeoutSession: URLSession
    let sharedDownloadSession: SharedFileDownloadSession
    let relayBurstPacer = RelayBurstPacer()

    /// Lightweight per-host adaptive pacer activated briefly after a relay or E2EE transient 429
    /// (`tunnel_rate_limited`, `tunnel_ip_busy`, `tunnel_busy`, `e2ee_rpc_busy`).
    /// Zero overhead in steady state; when active, spaces outbound E2EE dispatches (~22 req/s)
    /// so unbundled Vite/Next DevPreview module waterfalls glide cleanly through legacy 30 req/s relays.
    nonisolated final class RelayBurstPacer: Sendable {
        static let pacingWindowSeconds: TimeInterval = 3.5
        static let slotIntervalSeconds: TimeInterval = 0.045
        static let initialPauseSeconds: TimeInterval = 0.14
        static let maxQueueHorizonSeconds: TimeInterval = 6.0
        private static let maxTrackedHosts = 32

        private struct HostState {
            var pacedUntil: TimeInterval
            var nextSlot: TimeInterval
        }

        private let lock = OSAllocatedUnfairLock(initialState: [String: HostState]())

        func recordThrottle(host: String, now: TimeInterval = CFAbsoluteTimeGetCurrent()) {
            let clean = NetworkTransport.extractHost(from: host)
            guard !clean.isEmpty, !NetworkTransport.isLocalOrPrivateHost(clean) else { return }
            lock.withLock { map in
                if map.count >= Self.maxTrackedHosts && map[clean] == nil {
                    map = map.filter { $0.value.pacedUntil > now }
                    if map.count >= Self.maxTrackedHosts,
                       let oldestKey = map.min(by: { $0.value.pacedUntil < $1.value.pacedUntil })?.key {
                        map.removeValue(forKey: oldestKey)
                    }
                }
                let prev = map[clean]
                let pacedUntil = max(prev?.pacedUntil ?? 0, now + Self.pacingWindowSeconds)
                let minNext = now + Self.initialPauseSeconds
                let maxNext = now + Self.maxQueueHorizonSeconds
                let nextSlot = min(max(prev?.nextSlot ?? 0, minNext), maxNext)
                map[clean] = HostState(pacedUntil: pacedUntil, nextSlot: nextSlot)
            }
        }

        func reserveDelaySeconds(for host: String, now: TimeInterval = CFAbsoluteTimeGetCurrent()) -> TimeInterval {
            let clean = NetworkTransport.extractHost(from: host)
            guard !clean.isEmpty else { return 0 }
            return lock.withLock { map in
                guard var st = map[clean] else { return 0 }
                if now >= st.pacedUntil {
                    map.removeValue(forKey: clean)
                    return 0
                }
                let maxHorizon = now + Self.maxQueueHorizonSeconds
                let slot = min(max(now, st.nextSlot), maxHorizon)
                st.nextSlot = min(slot + Self.slotIntervalSeconds, maxHorizon)
                map[clean] = st
                return max(0, slot - now)
            }
        }

        func clearAll() {
            lock.withLock { $0.removeAll() }
        }
    }
    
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
        config.httpMaximumConnectionsPerHost = 12
        config.httpShouldSetCookies = false
        config.httpCookieAcceptPolicy = .never
        config.httpCookieStorage = nil
        config.protocolClasses = [DemoURLProtocol.self] + (config.protocolClasses ?? [])
        self.fallbackSession = URLSession(configuration: config, delegate: redirectGuardDelegate, delegateQueue: nil)

        let longConfig = URLSessionConfiguration.default
        longConfig.timeoutIntervalForRequest = 190
        longConfig.timeoutIntervalForResource = 300
        longConfig.httpMaximumConnectionsPerHost = 12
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

        if originalRequest?.value(forHTTPHeaderField: "X-Mgy-Dev-Preview-Mount")?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "root" {
            // Root-mounted DevPreview loopback proxy handles 3xx Location rewriting and passes
            // redirects directly to WKWebView so browser URL and SPA history stay in sync.
            return nil
        }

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
    
    nonisolated static func isExcludedEndpointHealPath(_ path: String) -> Bool {
        let normalized = path.lowercased()
        return normalized == "/healthz"
            || normalized == "/readyz"
            || normalized == "/api/v1/auth/pair"
            || normalized.hasPrefix("/api/v1/auth/pair/")
            || normalized == "/api/v1/e2ee/pair"
            || normalized.hasPrefix("/api/v1/e2ee/pair/")
    }

    nonisolated static func isUnauthenticatedProbePath(_ path: String) -> Bool {
        let normalized = path.lowercased()
        return normalized == "/healthz" || normalized == "/readyz"
    }

    nonisolated static func hasAuthCredentials(_ request: URLRequest) -> Bool {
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
    func decorateResponse(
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

    nonisolated static func isPrivateOrLoopbackIPv4(_ octets: (UInt8, UInt8, UInt8, UInt8)) -> Bool {
        let (a, b, _, _) = octets
        if a == 10 || a == 127 { return true }
        if a == 192 && b == 168 { return true }
        if a == 172 && b >= 16 && b <= 31 { return true }
        return false
    }

    nonisolated static func isTailscaleIPv4(_ octets: (UInt8, UInt8, UInt8, UInt8)) -> Bool {
        octets.0 == 100 && octets.1 >= 64 && octets.1 <= 127
    }

    nonisolated static func extractIPv4MappedFromIPv6(_ bytes: [UInt8]) -> (UInt8, UInt8, UInt8, UInt8)? {
        guard bytes.count == 16,
              bytes[0..<10].allSatisfy({ $0 == 0 }),
              bytes[10] == 0xFF,
              bytes[11] == 0xFF else {
            return nil
        }
        return (bytes[12], bytes[13], bytes[14], bytes[15])
    }

    nonisolated static func isLoopbackIPv6(_ bytes: [UInt8]) -> Bool {
        bytes.count == 16 && bytes[0..<15].allSatisfy({ $0 == 0 }) && bytes[15] == 1
    }

    nonisolated static func isTailscaleIPv6Bytes(_ bytes: [UInt8]) -> Bool {
        bytes.count == 16
            && bytes[0] == 0xFD
            && bytes[1] == 0x7A
            && bytes[2] == 0x11
            && bytes[3] == 0x5C
            && bytes[4] == 0xA1
            && bytes[5] == 0xE0
    }

    nonisolated static func isPrivateLanIPv6Bytes(_ bytes: [UInt8]) -> Bool {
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

    struct GatewayConfigCacheState: Sendable {
        var hosts: Set<String> = []
        var origins: Set<String> = []
        var loaded: Bool = false
    }

    static let gatewayConfigCacheLock = OSAllocatedUnfairLock(initialState: GatewayConfigCacheState())
    static let gatewayConfigObserverToken: NSObjectProtocol = NotificationCenter.default.addObserver(
        forName: UserDefaults.didChangeNotification,
        object: UserDefaults.standard,
        queue: nil
    ) { _ in
        NetworkTransport.invalidateConfiguredGatewayCache()
    }

    public static func invalidateConfiguredGatewayCache() {
        gatewayConfigCacheLock.withLock { $0.loaded = false }
    }

    static func snapshotConfiguredGatewayConfig() -> (hosts: Set<String>, origins: Set<String>) {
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

    nonisolated static func isOfficialManagedHost(_ host: String) -> Bool {
        let clean = host.trimmingCharacters(in: CharacterSet(charactersIn: "[]")).lowercased()
        if clean == "multigravity.app" || clean.hasSuffix(".multigravity.app")
            || clean == "jiuge.space" || clean.hasSuffix(".jiuge.space") {
            return true
        }
        return RelayPoolResolver.shared.isPoolDomainHost(clean)
    }

    nonisolated static let publicAndDynamicDNSSuffixes: Set<String> = [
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

    nonisolated static func isSharedMultiTenantHost(_ host: String) -> Bool {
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
    func sendRaw(_ req: URLRequest, preferCellular: Bool, isIdempotentOverride: Bool? = nil) async throws -> (Data, URLResponse, Bool) {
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
                    let canFallbackAfterDispatch = isIdempotentOverride ?? Self.isIdempotentForTransientRetry(req)
                    if isTimedOut || !canFallbackAfterDispatch {
                        throw underlying
                    }
                    // Safe read / explicitly idempotent request (including E2EE-wrapped GETs) that hit a
                    // mid-flight transport reset: fall back to system URLSession immediately.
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

    static func isIdempotentForTransientRetry(_ req: URLRequest) -> Bool {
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

    enum OuterTransientRateLimitKind: Equatable, Sendable {
        /// Relay-layer backpressure (`tunnel_busy`, `tunnel_ip_busy`, `tunnel_rate_limited`):
        /// rejected before reaching the `mgy` gateway, safe to retry any method.
        case relayBackpressure
        /// Gateway E2EE large-RPC backpressure (`e2ee_rpc_busy`):
        /// safe to retry idempotent requests (GET/HEAD/OPTIONS/safe reads).
        case gatewayRPCBusy
    }

    static let maxTransientRateLimitRetries = 4

    static func outerErrorCode(headers: [AnyHashable: Any]? = nil, data: Data) -> String {
        if let headers,
           let hdr = headers.first(where: { String(describing: $0.key).caseInsensitiveCompare("X-Mgy-Error") == .orderedSame })?.value {
            let clean = String(describing: hdr).trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if !clean.isEmpty { return clean }
        }
        if !data.isEmpty,
           let obj = try? JSONSerialization.jsonObject(with: Data(data.prefix(512))) as? [String: Any],
           let err = obj["error"] as? String {
            let clean = err.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            if !clean.isEmpty { return clean }
        }
        return ""
    }

    static func classifyOuterTransientRateLimit(
        statusCode: Int,
        headers: [AnyHashable: Any]? = nil,
        data: Data
    ) -> OuterTransientRateLimitKind? {
        guard statusCode == 429 else { return nil }
        let code = outerErrorCode(headers: headers, data: data)
        if !code.isEmpty {
            switch code {
            case "tunnel_busy", "tunnel_ip_busy", "tunnel_rate_limited":
                return .relayBackpressure
            case "e2ee_rpc_busy":
                return .gatewayRPCBusy
            case "e2ee_decrypt_rate_limited", "tunnel_quota_exceeded":
                return nil
            default:
                break
            }
        }
        let snippet = String(data: data.prefix(256), encoding: .utf8)?.lowercased() ?? ""
        if snippet.contains("e2ee_decrypt_rate_limited") || snippet.contains("tunnel_quota_exceeded") {
            return nil
        }
        if snippet.contains("tunnel_busy") || snippet.contains("tunnel_ip_busy") || snippet.contains("tunnel_rate_limited") {
            return .relayBackpressure
        }
        if snippet.contains("e2ee_rpc_busy") {
            return .gatewayRPCBusy
        }
        return nil
    }

    static func isRelayTunnelBusy(statusCode: Int, headers: [AnyHashable: Any]? = nil, data: Data) -> Bool {
        classifyOuterTransientRateLimit(statusCode: statusCode, headers: headers, data: data) == .relayBackpressure
    }

    static func transientRateLimitBackoffSeconds(
        attempt: Int,
        retryAfterHeader: String? = nil,
        jitterUnit: Double = Double.random(in: 0.0...1.0)
    ) -> TimeInterval {
        let bases: [TimeInterval] = [0.22, 0.45, 0.85, 1.35]
        let idx = max(0, min(attempt, bases.count - 1))
        let clampedJitter = max(0.0, min(1.0, jitterUnit))
        var delay = bases[idx] + clampedJitter * 0.25
        // mgy-relay sets Retry-After: 1 due to HTTP integer-second granularity even though token bucket
        // refills sub-second; honor Retry-After > 1 (capped to 2.5s) while letting attempt 0 recover fast.
        if let raw = retryAfterHeader?.trimmingCharacters(in: .whitespacesAndNewlines),
           let parsed = Int(raw), parsed > 1 {
            delay = max(delay, min(TimeInterval(parsed), 2.5))
        }
        return min(delay, 2.5)
    }

    static func isGatewayUpstreamUnavailableResponse(statusCode: Int, headers: [AnyHashable: Any]? = nil, data: Data) -> Bool {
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

    static func isOuterRelayRetryableStatus(
        _ statusCode: Int,
        headers: [AnyHashable: Any]? = nil,
        data: Data
    ) -> (retryable: Bool, preGateway: Bool) {
        switch statusCode {
        case 503:
            if isGatewayUpstreamUnavailableResponse(statusCode: statusCode, headers: headers, data: data) {
                return (false, false)
            }
            // Relay `gateway_offline` / `relay_capacity_full` (or edge 503): never reached mgy gateway.
            return (true, true)
        case 530:
            // Cloudflare Argo Tunnel offline (e.g. error code 1033 after legacy CF tunnel retirement): never reached mgy gateway.
            return (true, true)
        case 429:
            switch classifyOuterTransientRateLimit(statusCode: statusCode, headers: headers, data: data) {
            case .relayBackpressure:
                return (true, true)
            case .gatewayRPCBusy:
                return (true, false)
            case nil:
                return (false, false)
            }
        case 502, 520, 521, 522, 523, 524:
            // Relay `gateway_unreachable` (e.g. single dead yamux slot) or Cloudflare edge blip.
            return (true, false)
        default:
            return (false, false)
        }
    }

    static func isRetryableTransportError(_ error: Error) -> Bool {
        guard let urlErr = error as? URLError else { return false }
        switch urlErr.code {
        case .networkConnectionLost, .cannotConnectToHost, .cannotFindHost, .dnsLookupFailed, .secureConnectionFailed:
            return true
        default:
            return false
        }
    }

    static func rewrittenRequest(_ req: URLRequest, toBaseURL base: URL) -> URLRequest? {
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

    static func isInvalidInnerRequestError(statusCode: Int, data: Data) -> Bool {
        guard statusCode == 400 else { return false }
        let snippet = String(data: data.prefix(256), encoding: .utf8)?.lowercased() ?? ""
        return snippet.contains("invalid_inner_request")
    }
}
