import CryptoKit
import Foundation
import Network
import os
import Security

/// Localhost-only (`127.0.0.1:<ephemeral>`) HTTP/1.1 + RFC 6455 WebSocket reverse proxy
/// backing the embedded iPad Desktop Workbench `WKWebView`.
///
/// All upstream HTTP requests and `/gateway/rpc-mux` WebSockets are forwarded through the native
/// `NetworkTransport` + `GatewayWebSocketTask` stack so the embedded workbench automatically inherits:
/// - Zero-knowledge E2EE (`E2EECrypto`) without requiring `WKAppBoundDomains` Service Workers
/// - Cloudflare Anycast optimized edge acceleration + Error 1034 self-healing
/// - Tailscale cleartext HTTP/WS ATS bypass (`NWConnection`)
/// - Origin-scoped Cloudflare Access headers, LAN <-> Cloud failover, and paired Bearer auth
///
/// Security model:
/// - Strictly bound to IPv4 loopback `127.0.0.1` via `NWParameters.requiredLocalEndpoint`.
/// - Every request must present exact `Host: 127.0.0.1:<port>`.
/// - Initial navigation loads `/__mgy_app_boot?s=<256-bit-secret>&target=<relativePath>`, which
///   validates `s` in constant time, sets `HttpOnly; SameSite=Strict` cookie `__mgy_loopback_sid`,
///   and 302-redirects to `target`.
/// - All subsequent HTTP and WebSocket requests must carry the matching `__mgy_loopback_sid`
///   cookie (and exact loopback `Origin` on WebSocket upgrades); `__mgy_loopback_sid` is stripped
///   before forwarding upstream.
public nonisolated final class DesktopWorkbenchLoopbackProxy: @unchecked Sendable {
    public static let bootstrapPath = "/__mgy_app_boot"
    public static let sessionCookieName = "__mgy_loopback_sid"
    public static let devPreviewMountHeader = "X-Mgy-Dev-Preview-Mount"
    public static let upstreamSetCookiesHeader = "X-Mgy-Upstream-Set-Cookies"
    private static let wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
    private static let maxHeaderBytes = 64 * 1024
    private static let maxRequestBodyBytes = 64 * 1024 * 1024
    private static let maxWSFrameBytes = 16 * 1024 * 1024

    private static let hopByHopRequestHeaders: Set<String> = [
        "host", "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
        "te", "trailer", "transfer-encoding", "upgrade", "accept-encoding",
        "origin", "referer", "sec-fetch-dest", "sec-fetch-mode", "sec-fetch-site", "sec-fetch-user",
        "sec-websocket-key", "sec-websocket-version", "sec-websocket-extensions", "sec-websocket-protocol"
    ]

    private static let hopByHopResponseHeaders: Set<String> = [
        "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
        "te", "trailer", "transfer-encoding", "upgrade", "content-encoding", "content-length"
    ]

    public struct StartResult: Sendable {
        public let port: UInt16
        public let restarted: Bool
    }

    private struct State {
        var listener: NWListener?
        var port: UInt16 = 0
        var isRunning: Bool = false
        var isStarting: Bool = false
        var startupGeneration: UInt64 = 0
        var secret: String = DesktopWorkbenchLoopbackProxy.generateSecretHex()
        var activeConnections: [ObjectIdentifier: NWConnection] = [:]
        var activeWebSockets: [ObjectIdentifier: GatewayWebSocketTask] = [:]
        var startupWaiters: [@Sendable (Result<StartResult, Error>) -> Void] = []
        var startupTimeoutItem: DispatchWorkItem? = nil
    }

    private let stateLock = OSAllocatedUnfairLock(initialState: State())
    private let listenerQueue = DispatchQueue(label: "com.multigravity.desktop.loopback.listener", qos: .userInitiated)
    private let connectionQueue = DispatchQueue(label: "com.multigravity.desktop.loopback.conn", qos: .userInitiated, attributes: .concurrent)

    private let resolveUpstreamEndpoints: @Sendable () async -> (primary: URL?, fallbackCloud: URL?)
    private let onDesktopStatusObserved: (@Sendable (String) -> Void)?
    private let onDiagnosticEvent: (@Sendable (String, String) -> Void)?
    private let allowedPathPrefix: String?
    private let upstreamMountPrefix: String?
    private let injectDesktopCookies: Bool

    public init(
        resolveUpstreamEndpoints: @escaping @Sendable () async -> (primary: URL?, fallbackCloud: URL?),
        onDesktopStatusObserved: (@Sendable (String) -> Void)? = nil,
        allowedPathPrefix: String? = nil,
        upstreamMountPrefix: String? = nil,
        injectDesktopCookies: Bool = true,
        onDiagnosticEvent: (@Sendable (String, String) -> Void)? = nil
    ) {
        self.resolveUpstreamEndpoints = resolveUpstreamEndpoints
        self.onDesktopStatusObserved = onDesktopStatusObserved
        self.onDiagnosticEvent = onDiagnosticEvent
        let cleanPrefix = allowedPathPrefix?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        if let cleanPrefix, !cleanPrefix.isEmpty {
            self.allowedPathPrefix = "/\(cleanPrefix)"
        } else {
            self.allowedPathPrefix = nil
        }
        let cleanMount = upstreamMountPrefix?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        if let cleanMount, !cleanMount.isEmpty {
            self.upstreamMountPrefix = "/\(cleanMount)"
        } else {
            self.upstreamMountPrefix = nil
        }
        self.injectDesktopCookies = injectDesktopCookies
    }

    deinit {
        stop()
    }

    public var currentPort: UInt16 {
        stateLock.withLock { $0.isRunning ? $0.port : 0 }
    }

    public var originURL: URL? {
        let p = currentPort
        guard p > 0 else { return nil }
        return URL(string: "http://127.0.0.1:\(p)")
    }

    public func isOwnOrigin(_ url: URL?) -> Bool {
        guard let url, let port = currentPort > 0 ? Int(currentPort) : nil else { return false }
        return url.scheme?.lowercased() == "http"
            && url.host?.lowercased() == "127.0.0.1"
            && url.port == port
    }

    public func bootstrapURL(cascadeID: String? = nil, langPref: String = "auto") -> URL? {
        let (port, secret) = stateLock.withLock { ($0.isRunning ? $0.port : UInt16(0), $0.secret) }
        guard port > 0 else { return nil }
        let desktopLang = Self.desktopLangQueryParam(langPref)
        let cleanCascade = cascadeID?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .nilIfEmpty
            .flatMap { id -> String? in
                (id.contains("/") || id.contains("..")) ? nil : id
            }
        let targetPath: String
        if let cid = cleanCascade,
           let encodedID = cid.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) {
            targetPath = "/c/\(encodedID)?view=desktop&embed=app&lang=\(desktopLang)"
        } else {
            targetPath = "/?view=desktop&embed=app&lang=\(desktopLang)"
        }
        var comps = URLComponents()
        comps.scheme = "http"
        comps.host = "127.0.0.1"
        comps.port = Int(port)
        comps.path = Self.bootstrapPath
        comps.queryItems = [
            URLQueryItem(name: "s", value: secret),
            URLQueryItem(name: "target", value: targetPath)
        ]
        return comps.url
    }

    public func bootstrapURL(targetPath: String) -> URL? {
        let (port, secret) = stateLock.withLock { ($0.isRunning ? $0.port : UInt16(0), $0.secret) }
        guard port > 0 else { return nil }
        let safeTarget: String?
        if let upstreamMountPrefix {
            safeTarget = Self.sanitizeRootBootstrapTarget(targetPath, mountPrefix: upstreamMountPrefix)
        } else {
            safeTarget = Self.sanitizeScopedBootstrapTarget(targetPath, allowedPrefix: allowedPathPrefix)
        }
        guard let safeTarget else {
            return nil
        }
        var comps = URLComponents()
        comps.scheme = "http"
        comps.host = "127.0.0.1"
        comps.port = Int(port)
        comps.path = Self.bootstrapPath
        comps.queryItems = [
            URLQueryItem(name: "s", value: secret),
            URLQueryItem(name: "target", value: safeTarget)
        ]
        return comps.url
    }

    public func cascadeURL(cascadeID: String, langPref: String = "auto") -> URL? {
        let port = currentPort
        guard port > 0 else { return nil }
        let clean = cascadeID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty, !clean.contains("/"), !clean.contains(".."),
              let encoded = clean.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) else {
            return nil
        }
        let desktopLang = Self.desktopLangQueryParam(langPref)
        return URL(string: "http://127.0.0.1:\(port)/c/\(encoded)?view=desktop&embed=app&lang=\(desktopLang)")
    }

    /// Ensures the loopback listener is active. Returns `restarted = true` if a new listener/port was bound.
    /// Concurrent callers during an in-flight startup coalesce onto the same `NWListener` instead of cancelling each other.
    public func ensureStarted() async throws -> StartResult {
        enum StartAction {
            case alreadyRunning(UInt16)
            case joinInFlight
            case startNew(UInt64)
        }

        return try await withCheckedThrowingContinuation { continuation in
            let action: StartAction = stateLock.withLock { st in
                if st.isRunning, st.port > 0, let l = st.listener, l.state == .ready {
                    return .alreadyRunning(st.port)
                }
                if st.isStarting {
                    st.startupWaiters.append { result in
                        continuation.resume(with: result)
                    }
                    return .joinInFlight
                }
                st.isStarting = true
                st.startupGeneration &+= 1
                let generation = st.startupGeneration
                st.startupWaiters.append { result in
                    continuation.resume(with: result)
                }
                return .startNew(generation)
            }

            switch action {
            case .alreadyRunning(let port):
                continuation.resume(returning: StartResult(port: port, restarted: false))
            case .joinInFlight:
                return
            case .startNew(let generation):
                startNewListenerForPendingWaiters(generation: generation)
            }
        }
    }

    private func completeStartup(for listener: NWListener, generation: UInt64, result: Result<StartResult, Error>) {
        let (waiters, timer, shouldCancelListener) = stateLock.withLock { st -> ([@Sendable (Result<StartResult, Error>) -> Void], DispatchWorkItem?, Bool) in
            guard st.listener === listener, st.isStarting, st.startupGeneration == generation else {
                return ([], nil, false)
            }
            st.isStarting = false
            let t = st.startupTimeoutItem
            st.startupTimeoutItem = nil
            let w = st.startupWaiters
            st.startupWaiters.removeAll()
            switch result {
            case .success(let startResult):
                st.port = startResult.port
                st.isRunning = true
                return (w, t, false)
            case .failure:
                st.port = 0
                st.isRunning = false
                st.listener = nil
                return (w, t, true)
            }
        }
        timer?.cancel()
        if shouldCancelListener {
            listener.stateUpdateHandler = nil
            listener.newConnectionHandler = nil
            listener.cancel()
        }
        for waiter in waiters {
            waiter(result)
        }
    }

    private func startNewListenerForPendingWaiters(generation: UInt64) {
        // Tear down any dead prior listener/sockets ONLY if this startup generation is still current,
        // preventing an ABA race if `stop()` + a newer `ensureStarted()` interleaved before we acquired the lock.
        let (stillCurrent, oldListener, oldConns, oldSockets, oldTimer) = stateLock.withLock { st -> (Bool, NWListener?, [NWConnection], [GatewayWebSocketTask], DispatchWorkItem?) in
            guard st.isStarting, st.startupGeneration == generation else {
                return (false, nil, [], [], nil)
            }
            let l = st.listener
            let c = Array(st.activeConnections.values)
            let ws = Array(st.activeWebSockets.values)
            let t = st.startupTimeoutItem
            st.listener = nil
            st.port = 0
            st.isRunning = false
            st.startupTimeoutItem = nil
            st.activeConnections.removeAll()
            st.activeWebSockets.removeAll()
            return (true, l, c, ws, t)
        }
        guard stillCurrent else { return }
        oldTimer?.cancel()
        oldListener?.stateUpdateHandler = nil
        oldListener?.newConnectionHandler = nil
        oldListener?.cancel()
        for ws in oldSockets { ws.cancel() }
        for c in oldConns { c.cancel() }

        let params = NWParameters.tcp
        params.allowLocalEndpointReuse = true
        params.requiredLocalEndpoint = NWEndpoint.hostPort(host: .ipv4(.loopback), port: .any)

        let listener: NWListener
        do {
            listener = try NWListener(using: params)
        } catch {
            let waiters = stateLock.withLock { st -> [@Sendable (Result<StartResult, Error>) -> Void] in
                guard st.isStarting, st.startupGeneration == generation else { return [] }
                st.isStarting = false
                let w = st.startupWaiters
                st.startupWaiters.removeAll()
                return w
            }
            for waiter in waiters {
                waiter(.failure(error))
            }
            return
        }

        let secret = Self.generateSecretHex()
        let timeoutWork = DispatchWorkItem { [weak self] in
            self?.completeStartup(for: listener, generation: generation, result: .failure(URLError(.timedOut)))
        }

        let registered = stateLock.withLock { st -> Bool in
            guard st.isStarting, st.startupGeneration == generation else { return false }
            st.listener = listener
            st.port = 0
            st.isRunning = false
            st.secret = secret
            st.startupTimeoutItem = timeoutWork
            return true
        }
        guard registered else {
            timeoutWork.cancel()
            listener.cancel()
            return
        }

        listener.newConnectionHandler = { [weak self] conn in
            self?.acceptConnection(conn)
        }

        listener.stateUpdateHandler = { [weak self] state in
            guard let self else {
                listener.cancel()
                return
            }
            switch state {
            case .ready:
                if let rawPort = listener.port?.rawValue, rawPort > 0 {
                    self.completeStartup(for: listener, generation: generation, result: .success(StartResult(port: rawPort, restarted: true)))
                } else {
                    self.completeStartup(for: listener, generation: generation, result: .failure(URLError(.cannotConnectToHost)))
                }
            case .failed(let error):
                self.stateLock.withLock { st in
                    if st.listener === listener && !st.isStarting {
                        st.isRunning = false
                        st.port = 0
                    }
                }
                self.completeStartup(for: listener, generation: generation, result: .failure(error))
            case .cancelled:
                self.stateLock.withLock { st in
                    if st.listener === listener && !st.isStarting {
                        st.isRunning = false
                        st.port = 0
                    }
                }
                self.completeStartup(for: listener, generation: generation, result: .failure(URLError(.cancelled)))
            default:
                break
            }
        }

        listener.start(queue: listenerQueue)
        listenerQueue.asyncAfter(deadline: .now() + 5.0, execute: timeoutWork)
    }

    public func stop() {
        let (listener, conns, sockets, timer, waiters) = stateLock.withLock { st -> (NWListener?, [NWConnection], [GatewayWebSocketTask], DispatchWorkItem?, [@Sendable (Result<StartResult, Error>) -> Void]) in
            let l = st.listener
            let c = Array(st.activeConnections.values)
            let ws = Array(st.activeWebSockets.values)
            let t = st.startupTimeoutItem
            let w = st.startupWaiters
            st.listener = nil
            st.port = 0
            st.isRunning = false
            st.isStarting = false
            st.startupGeneration &+= 1
            st.startupTimeoutItem = nil
            st.startupWaiters.removeAll()
            st.activeConnections.removeAll()
            st.activeWebSockets.removeAll()
            return (l, c, ws, t, w)
        }
        timer?.cancel()
        for waiter in waiters {
            waiter(.failure(URLError(.cancelled)))
        }
        listener?.stateUpdateHandler = nil
        listener?.newConnectionHandler = nil
        listener?.cancel()
        for ws in sockets {
            ws.cancel()
        }
        for c in conns {
            c.cancel()
        }
    }

    // MARK: - Connection Loop

    private func acceptConnection(_ conn: NWConnection) {
        let key = ObjectIdentifier(conn)
        stateLock.withLock { $0.activeConnections[key] = conn }
        conn.start(queue: connectionQueue)
        Task.detached(priority: .userInitiated) { [weak self] in
            defer {
                conn.cancel()
                self?.stateLock.withLock { _ = $0.activeConnections.removeValue(forKey: key) }
            }
            guard let self else { return }
            await self.handleConnection(conn)
        }
    }

    private final class ConnectionReader: @unchecked Sendable {
        let conn: NWConnection
        var buffer = Data()

        init(conn: NWConnection) {
            self.conn = conn
        }

        func readChunk() async throws -> Data {
            try await withCheckedThrowingContinuation { cont in
                conn.receive(minimumIncompleteLength: 1, maximumLength: 65_536) { content, _, isComplete, error in
                    if let error {
                        cont.resume(throwing: error)
                    } else if let content, !content.isEmpty {
                        cont.resume(returning: content)
                    } else if isComplete {
                        cont.resume(returning: Data())
                    } else {
                        cont.resume(returning: Data())
                    }
                }
            }
        }

        func readExact(_ count: Int) async throws -> Data {
            while buffer.count < count {
                let chunk = try await readChunk()
                if chunk.isEmpty {
                    throw URLError(.networkConnectionLost)
                }
                buffer.append(chunk)
            }
            let out = Data(buffer.prefix(count))
            buffer.removeFirst(count)
            return out
        }

        func readUntil(_ delimiter: Data, maxBytes: Int) async throws -> Data? {
            while true {
                if let range = buffer.range(of: delimiter) {
                    let out = Data(buffer[..<range.lowerBound])
                    buffer.removeSubrange(..<range.upperBound)
                    return out
                }
                if buffer.count > maxBytes {
                    throw URLError(.cannotParseResponse)
                }
                let chunk = try await readChunk()
                if chunk.isEmpty {
                    if buffer.isEmpty { return nil }
                    throw URLError(.networkConnectionLost)
                }
                buffer.append(chunk)
            }
        }
    }

    private struct ParsedHTTPRequest {
        let method: String
        let rawTarget: String
        let path: String
        let rawQuery: String?
        let headers: [String: [String]]
        let body: Data

        func firstHeader(_ name: String) -> String? {
            headers[name.lowercased()]?.first
        }

        func combinedCookieHeader() -> String? {
            guard let values = headers["cookie"], !values.isEmpty else { return nil }
            let joined = values
                .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
                .filter { !$0.isEmpty }
                .joined(separator: "; ")
            return joined.isEmpty ? nil : joined
        }
    }

    private func handleConnection(_ conn: NWConnection) async {
        let reader = ConnectionReader(conn: conn)
        while stateLock.withLock({ $0.isRunning }) {
            let req: ParsedHTTPRequest
            do {
                guard let parsed = try await readHTTPRequest(reader: reader) else {
                    return
                }
                req = parsed
            } catch {
                return
            }

            let (expectedPort, secret) = stateLock.withLock { ($0.port, $0.secret) }
            guard Self.isValidLoopbackHostHeader(req.firstHeader("host"), expectedPort: expectedPort) else {
                await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Invalid host")
                return
            }

            if req.path == Self.bootstrapPath && req.method.uppercased() == "GET" {
                await handleBootstrap(req: req, secret: secret, conn: conn)
                return
            }

            let cookieSecret = Self.extractCookieValue(req.combinedCookieHeader(), name: Self.sessionCookieName)
            guard Self.constantTimeEquals(cookieSecret, secret) else {
                onDiagnosticEvent?("WARN", "Loopback 403 unauthorized session path=\(Self.redactedLogPath(req.path))")
                await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Unauthorized loopback session")
                return
            }

            if let upstreamMountPrefix {
                guard Self.isSafeRootMountedPath(req.path),
                      Self.mapLocalTargetToUpstream(req.rawTarget, mountPrefix: upstreamMountPrefix) != nil else {
                    onDiagnosticEvent?("WARN", "Loopback 403 invalid root-mount path=\(Self.redactedLogPath(req.path))")
                    await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Path out of scope")
                    return
                }
            } else {
                guard Self.isPathAllowedByScope(req.path, allowedPrefix: allowedPathPrefix) else {
                    onDiagnosticEvent?("WARN", "Loopback 403 out of scope path=\(Self.redactedLogPath(req.path))")
                    await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Path out of scope")
                    return
                }
            }

            let isWS = req.firstHeader("upgrade")?.caseInsensitiveCompare("websocket") == .orderedSame
                && (req.firstHeader("connection")?.lowercased().contains("upgrade") == true)
            if isWS {
                guard Self.isValidLoopbackOriginHeader(req.firstHeader("origin"), expectedPort: expectedPort) else {
                    onDiagnosticEvent?("WARN", "Loopback 403 invalid WS origin path=\(Self.redactedLogPath(req.path))")
                    await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Invalid WebSocket origin")
                    return
                }
                await handleWebSocketProxy(req: req, reader: reader, conn: conn)
                return
            }

            let effectiveSSEPath = upstreamMountPrefix.flatMap { Self.mapLocalTargetToUpstream(req.path, mountPrefix: $0) } ?? req.path
            if Self.isSidecarEventStreamRequest(method: req.method, path: effectiveSSEPath, acceptHeader: req.firstHeader("accept")) {
                let handled = await handleSidecarSSEViaRPCMux(req: req, reader: reader, conn: conn)
                if handled {
                    return
                }
            }

            let keepAlive = await handleHTTPForward(req: req, conn: conn)
            if !keepAlive {
                return
            }
        }
    }

    private func handleBootstrap(req: ParsedHTTPRequest, secret: String, conn: NWConnection) async {
        let queryItems = Self.parseQueryParams(req.rawQuery)
        guard Self.constantTimeEquals(queryItems["s"], secret) else {
            await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Invalid bootstrap token")
            return
        }
        let target: String
        if let upstreamMountPrefix {
            guard let rootTarget = Self.sanitizeRootBootstrapTarget(queryItems["target"], mountPrefix: upstreamMountPrefix) else {
                await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Invalid bootstrap target")
                return
            }
            target = rootTarget
        } else if let allowedPathPrefix {
            guard let scoped = Self.sanitizeScopedBootstrapTarget(queryItems["target"], allowedPrefix: allowedPathPrefix) else {
                await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Invalid bootstrap target")
                return
            }
            target = scoped
        } else {
            target = Self.sanitizeBootstrapTarget(queryItems["target"])
        }
        var head =
            "HTTP/1.1 302 Found\r\n" +
            "Location: \(target)\r\n" +
            "Set-Cookie: \(Self.sessionCookieName)=\(secret); Path=/; HttpOnly; SameSite=Strict\r\n"
        if injectDesktopCookies {
            head +=
                "Set-Cookie: agy_view_mode=desktop; Path=/; SameSite=Lax\r\n" +
                "Set-Cookie: mgy_app_embed=1; Path=/; SameSite=Lax\r\n"
        }
        head +=
            "Cache-Control: no-store\r\n" +
            "Content-Length: 0\r\n" +
            "Connection: close\r\n\r\n"
        try? await sendAll(conn, Data(head.utf8))
    }

    private func handleHTTPForward(req: ParsedHTTPRequest, conn: NWConnection) async -> Bool {
        let endpoints = await resolveUpstreamEndpoints()
        guard let primaryBase = endpoints.primary else {
            await sendSimpleResponse(conn, status: 503, reason: "Service Unavailable", body: "Gateway endpoint not configured")
            return false
        }

        let upstreamRawTarget: String
        if let upstreamMountPrefix {
            guard let mapped = Self.mapLocalTargetToUpstream(req.rawTarget, mountPrefix: upstreamMountPrefix) else {
                await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Path out of scope")
                return false
            }
            upstreamRawTarget = mapped
        } else {
            upstreamRawTarget = req.rawTarget
        }

        let buildUpstreamRequest: (URL) -> URLRequest? = { base in
            guard let targetURL = Self.buildUpstreamURL(base: base, rawTarget: upstreamRawTarget) else {
                return nil
            }
            var urlReq = URLRequest(url: targetURL)
            urlReq.httpMethod = req.method.uppercased()
            urlReq.timeoutInterval = 120
            var hasAcceptLang = false
            let isScopedSidecarOrPreview = (self.allowedPathPrefix != nil || self.upstreamMountPrefix != nil)
            for (k, values) in req.headers {
                if Self.hopByHopRequestHeaders.contains(k) || k == "cookie" || k == "authorization" {
                    continue
                }
                if isScopedSidecarOrPreview && Self.isPrivilegedSidecarBlockedHeader(k) {
                    continue
                }
                if k == "accept-language" { hasAcceptLang = true }
                for v in values {
                    urlReq.addValue(v, forHTTPHeaderField: k)
                }
            }
            if self.upstreamMountPrefix != nil {
                urlReq.setValue("root", forHTTPHeaderField: Self.devPreviewMountHeader)
            }
            let forwardedCookie = Self.stripLoopbackCookie(
                req.combinedCookieHeader(),
                injectDesktopCookies: self.injectDesktopCookies
            )
            if !forwardedCookie.isEmpty {
                urlReq.setValue(forwardedCookie, forHTTPHeaderField: "Cookie")
            }
            if let token = KeychainHelper.shared.read(key: .deviceToken)?.trimmingCharacters(in: .whitespacesAndNewlines),
               !token.isEmpty {
                urlReq.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
            if !hasAcceptLang {
                urlReq.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
            }
            if !req.body.isEmpty && urlReq.httpMethod != "GET" && urlReq.httpMethod != "HEAD" {
                urlReq.httpBody = req.body
            }
            return urlReq
        }

        guard let primaryReq = buildUpstreamRequest(primaryBase) else {
            await sendSimpleResponse(conn, status: 400, reason: "Bad Request", body: "Malformed target URL")
            return false
        }

        let data: Data
        let response: URLResponse
        var usedBase = primaryBase
        do {
            (data, response) = try await NetworkTransport.shared.send(request: primaryReq)
        } catch {
            // Automatic LAN -> Cloud failover when primary LAN fails and a cloud URL is configured.
            if let fallbackBase = endpoints.fallbackCloud,
               fallbackBase != primaryBase,
               NetworkTransport.isLanOnlyHost(primaryBase.host ?? ""),
               let fallbackReq = buildUpstreamRequest(fallbackBase) {
                do {
                    (data, response) = try await NetworkTransport.shared.send(request: fallbackReq)
                    usedBase = fallbackBase
                } catch let fallbackErr {
                    onDiagnosticEvent?("ERROR", "HTTP forward failed (fallback) \(req.method) \(Self.redactedLogPath(req.path)): \(fallbackErr.localizedDescription)")
                    await sendSimpleResponse(conn, status: 502, reason: "Bad Gateway", body: fallbackErr.localizedDescription)
                    return false
                }
            } else {
                onDiagnosticEvent?("ERROR", "HTTP forward failed \(req.method) \(Self.redactedLogPath(req.path)): \(error.localizedDescription)")
                await sendSimpleResponse(conn, status: 502, reason: "Bad Gateway", body: error.localizedDescription)
                return false
            }
        }

        guard let http = response as? HTTPURLResponse else {
            await sendSimpleResponse(conn, status: 502, reason: "Bad Gateway", body: "Non-HTTP upstream response")
            return false
        }

        if http.statusCode >= 400 {
            let errTag = Self.extractSafeDiagnosticErrorCode(headers: http.allHeaderFields, data: data)
            let errPart = errTag.map { " (\($0))" } ?? ""
            onDiagnosticEvent?(
                http.statusCode >= 500 ? "ERROR" : "WARN",
                "HTTP \(http.statusCode)\(errPart) \(req.method) \(Self.redactedLogPath(req.path))"
            )
        }

        if let desktopStatus = http.value(forHTTPHeaderField: "X-Mgy-Desktop-Status")?.trimmingCharacters(in: .whitespacesAndNewlines),
           !desktopStatus.isEmpty {
            onDesktopStatusObserved?(desktopStatus)
        }

        let clientWantsClose = req.firstHeader("connection")?.lowercased().contains("close") == true
        let isHead = req.method.uppercased() == "HEAD"
        let noBodyStatus = http.statusCode == 204 || http.statusCode == 304 || (100...199).contains(http.statusCode)
        let keepAlive = !clientWantsClose

        var head = "HTTP/1.1 \(http.statusCode) \(Self.reasonPhrase(for: http.statusCode))\r\n"
        for (rawKey, rawVal) in http.allHeaderFields {
            let name = String(describing: rawKey)
            guard Self.isValidHTTPHeaderName(name) else { continue }
            let lower = name.lowercased()
            if Self.hopByHopResponseHeaders.contains(lower) { continue }
            let val = Self.sanitizeHTTPHeaderValue(String(describing: rawVal))
            if lower == "set-cookie" {
                for single in Self.splitSetCookieHeader(val) {
                    if let clean = Self.sanitizeSetCookieForLoopback(single) {
                        head += "Set-Cookie: \(clean)\r\n"
                    }
                }
                continue
            }
            if lower == Self.upstreamSetCookiesHeader.lowercased() {
                if upstreamMountPrefix != nil {
                    for rawCookie in Self.parseUpstreamSetCookiesHeader(val) {
                        if let clean = Self.sanitizeSetCookieForLoopback(rawCookie, rejectReservedGatewayCookies: true) {
                            head += "Set-Cookie: \(clean)\r\n"
                        }
                    }
                }
                continue
            }
            if lower == "location" {
                var rewritten = Self.rewriteRedirectLocation(val, upstreamBase: usedBase)
                if let upstreamMountPrefix {
                    rewritten = Self.stripMountPrefixFromLocation(rewritten, mountPrefix: upstreamMountPrefix)
                }
                if !rewritten.isEmpty {
                    head += "Location: \(rewritten)\r\n"
                }
                continue
            }
            if lower == "content-security-policy" {
                let cleaned = Self.sanitizeHTTPHeaderValue(
                    val.replacingOccurrences(
                        of: "upgrade-insecure-requests;?",
                        with: "",
                        options: [.regularExpression, .caseInsensitive]
                    ).trimmingCharacters(in: .whitespacesAndNewlines)
                )
                if !cleaned.isEmpty {
                    head += "\(name): \(cleaned)\r\n"
                }
                continue
            }
            head += "\(name): \(val)\r\n"
        }

        let bodyOut = (isHead || noBodyStatus) ? Data() : data
        if !noBodyStatus {
            head += "Content-Length: \(bodyOut.count)\r\n"
        }
        head += "Connection: \(keepAlive ? "keep-alive" : "close")\r\n\r\n"

        var wire = Data(head.utf8)
        if !bodyOut.isEmpty {
            wire.append(bodyOut)
        }
        do {
            try await sendAll(conn, wire)
            return keepAlive
        } catch {
            return false
        }
    }

    // MARK: - WebSocket Proxy

    private func handleWebSocketProxy(
        req: ParsedHTTPRequest,
        reader: ConnectionReader,
        conn: NWConnection
    ) async {
        guard let clientKey = req.firstHeader("sec-websocket-key")?.trimmingCharacters(in: .whitespacesAndNewlines),
              !clientKey.isEmpty else {
            await sendSimpleResponse(conn, status: 400, reason: "Bad Request", body: "Missing Sec-WebSocket-Key")
            return
        }
        await runWebSocketSession(clientKey: clientKey, req: req, reader: reader, conn: conn)
    }

    private func runWebSocketSession(
        clientKey: String,
        req: ParsedHTTPRequest,
        reader: ConnectionReader,
        conn: NWConnection
    ) async {
        let endpoints = await resolveUpstreamEndpoints()
        guard let primaryBase = endpoints.primary else {
            await sendSimpleResponse(conn, status: 503, reason: "Service Unavailable", body: "Gateway endpoint not configured")
            return
        }

        let upstreamWSTarget: String
        if let upstreamMountPrefix {
            guard let mapped = Self.mapLocalTargetToUpstream(req.rawTarget, mountPrefix: upstreamMountPrefix) else {
                await sendSimpleResponse(conn, status: 403, reason: "Forbidden", body: "Path out of scope")
                return
            }
            upstreamWSTarget = mapped
        } else {
            upstreamWSTarget = req.rawTarget
        }

        let tryOpen: (URL) async -> GatewayWebSocketTask? = { base in
            guard let wsURL = Self.buildUpstreamWSURL(base: base, rawTarget: upstreamWSTarget) else { return nil }
            var wsReq = URLRequest(url: wsURL)
            wsReq.timeoutInterval = 15
            let forwardedCookie = Self.stripLoopbackCookie(
                req.combinedCookieHeader(),
                injectDesktopCookies: self.injectDesktopCookies
            )
            if !forwardedCookie.isEmpty {
                wsReq.setValue(forwardedCookie, forHTTPHeaderField: "Cookie")
            }
            wsReq.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
            if self.upstreamMountPrefix != nil {
                wsReq.setValue("root", forHTTPHeaderField: Self.devPreviewMountHeader)
            }
            if let token = KeychainHelper.shared.read(key: .deviceToken)?.trimmingCharacters(in: .whitespacesAndNewlines),
               !token.isEmpty {
                wsReq.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
            if let proto = req.firstHeader("sec-websocket-protocol")?.trimmingCharacters(in: .whitespacesAndNewlines),
               !proto.isEmpty {
                wsReq.setValue(proto, forHTTPHeaderField: "Sec-WebSocket-Protocol")
            }

            let box = OSAllocatedUnfairLock<GatewayWebSocketTask?>(initialState: nil)
            let ok: Bool = await withCheckedContinuation { cont in
                let settled = OSAllocatedUnfairLock(initialState: false)
                let finish: @Sendable (Bool) -> Void = { result in
                    let should = settled.withLock { done -> Bool in
                        if done { return false }
                        done = true
                        return true
                    }
                    if should { cont.resume(returning: result) }
                }
                let task = GatewayWebSocketTask(
                    request: wsReq,
                    requestTimeout: 15,
                    resourceTimeout: 600,
                    waitsForConnectivity: false,
                    onOpen: { finish(true) },
                    onClose: { finish(false) },
                    onFail: { _ in finish(false) }
                )
                box.withLock { $0 = task }
                task.resume()
                self.connectionQueue.asyncAfter(deadline: .now() + 15.0) {
                    finish(false)
                }
            }
            guard ok, let task = box.withLock({ $0 }) else {
                box.withLock({ $0 })?.cancel()
                return nil
            }
            return task
        }

        var upstreamWS = await tryOpen(primaryBase)
        if upstreamWS == nil,
           let fallback = endpoints.fallbackCloud,
           fallback != primaryBase,
           NetworkTransport.isLanOnlyHost(primaryBase.host ?? "") {
            upstreamWS = await tryOpen(fallback)
        }

        guard let wsTask = upstreamWS else {
            onDiagnosticEvent?("WARN", "WS upgrade failed path=\(Self.redactedLogPath(req.path))")
            await sendSimpleResponse(conn, status: 502, reason: "Bad Gateway", body: "Upstream WebSocket failed")
            return
        }

        let wsID = ObjectIdentifier(wsTask)
        stateLock.withLock { $0.activeWebSockets[wsID] = wsTask }
        defer {
            wsTask.cancel()
            stateLock.withLock { _ = $0.activeWebSockets.removeValue(forKey: wsID) }
        }

        let accept = Self.computeWebSocketAccept(clientKey: clientKey)
        var handshake =
            "HTTP/1.1 101 Switching Protocols\r\n" +
            "Upgrade: websocket\r\n" +
            "Connection: Upgrade\r\n" +
            "Sec-WebSocket-Accept: \(accept)\r\n"
        if let negotiated = wsTask.negotiatedSubprotocol.map({ Self.sanitizeHTTPHeaderValue($0).trimmingCharacters(in: .whitespacesAndNewlines) }),
           !negotiated.isEmpty {
            handshake += "Sec-WebSocket-Protocol: \(negotiated)\r\n"
        }
        handshake += "\r\n"
        do {
            try await sendAll(conn, Data(handshake.utf8))
        } catch {
            return
        }

        let closedLock = OSAllocatedUnfairLock(initialState: false)
        let sendLock = DispatchQueue(label: "com.multigravity.desktop.loopback.ws.frame")

        let sendLocalFrame: @Sendable (UInt8, Data) -> Void = { opcode, payload in
            guard !closedLock.withLock({ $0 }) else { return }
            let encoded = Self.encodeServerWSFrame(opcode: opcode, payload: payload)
            sendLock.async {
                guard !closedLock.withLock({ $0 }) else { return }
                conn.send(content: encoded, completion: .contentProcessed { err in
                    if err != nil {
                        closedLock.withLock { $0 = true }
                        conn.cancel()
                    }
                })
            }
        }

        // Pump 1: Upstream GatewayWebSocketTask -> Local WebView socket
        let upstreamPump = Task.detached(priority: .userInitiated) {
            while !closedLock.withLock({ $0 }) {
                let result: Result<GatewayWebSocketTask.Message, any Error> = await withCheckedContinuation { cont in
                    wsTask.receive { res in
                        cont.resume(returning: res)
                    }
                }
                switch result {
                case .success(.string(let text)):
                    sendLocalFrame(0x1, Data(text.utf8))
                case .success(.data(let data)):
                    sendLocalFrame(0x2, data)
                case .failure:
                    sendLocalFrame(0x8, Data([0x03, 0xE8]))
                    closedLock.withLock { $0 = true }
                    conn.cancel()
                    return
                }
            }
        }

        // Pump 2: Local WebView socket -> Upstream GatewayWebSocketTask
        var fragOpcode: UInt8 = 0
        var fragBuf = Data()
        do {
            while !closedLock.withLock({ $0 }) && stateLock.withLock({ $0.isRunning }) {
                guard let frame = try await Self.readClientWSFrame(reader: reader) else {
                    break
                }
                switch frame.opcode {
                case 0x8: // Close
                    closedLock.withLock { $0 = true }
                    upstreamPump.cancel()
                    return
                case 0x9: // Ping -> Pong
                    sendLocalFrame(0xA, frame.payload)
                case 0xA: // Pong
                    break
                case 0x1, 0x2:
                    if frame.fin {
                        if frame.opcode == 0x1 {
                            let text = String(data: frame.payload, encoding: .utf8) ?? ""
                            wsTask.send(.string(text)) { _ in }
                        } else {
                            wsTask.send(.data(frame.payload)) { _ in }
                        }
                    } else {
                        fragOpcode = frame.opcode
                        fragBuf = frame.payload
                    }
                case 0x0: // Continuation
                    if fragOpcode != 0 {
                        guard fragBuf.count + frame.payload.count <= Self.maxWSFrameBytes else {
                            throw URLError(.dataLengthExceedsMaximum)
                        }
                        fragBuf.append(frame.payload)
                        if frame.fin {
                            let full = fragBuf
                            let op = fragOpcode
                            fragBuf = Data()
                            fragOpcode = 0
                            if op == 0x1 {
                                let text = String(data: full, encoding: .utf8) ?? ""
                                wsTask.send(.string(text)) { _ in }
                            } else {
                                wsTask.send(.data(full)) { _ in }
                            }
                        }
                    }
                default:
                    break
                }
            }
        } catch {
            // Local socket closed
        }
        closedLock.withLock { $0 = true }
        upstreamPump.cancel()
    }

    // MARK: - Sidecar SSE Streaming over /gateway/rpc-mux

    private static let rpcMuxOpen: UInt8 = 1
    private static let rpcMuxCancel: UInt8 = 3
    private static let rpcMuxHead: UInt8 = 4
    private static let rpcMuxChunk: UInt8 = 5
    private static let rpcMuxEnd: UInt8 = 6
    private static let rpcMuxErr: UInt8 = 7

    private func handleSidecarSSEViaRPCMux(
        req: ParsedHTTPRequest,
        reader: ConnectionReader,
        conn: NWConnection
    ) async -> Bool {
        let endpoints = await resolveUpstreamEndpoints()
        guard let primaryBase = endpoints.primary else {
            return false
        }

        let queryParams = Self.parseQueryParams(req.rawQuery)
        let nodeKey = queryParams["mgy_node"]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        var muxComps = URLComponents()
        muxComps.path = "/gateway/rpc-mux"
        if !nodeKey.isEmpty {
            muxComps.queryItems = [URLQueryItem(name: "mgy_node", value: nodeKey)]
        }
        let muxPath = muxComps.string ?? "/gateway/rpc-mux"

        let tryOpenMux: (URL) async -> GatewayWebSocketTask? = { base in
            guard let wsURL = Self.buildUpstreamWSURL(base: base, rawTarget: muxPath) else { return nil }
            var wsReq = URLRequest(url: wsURL)
            wsReq.timeoutInterval = 15
            wsReq.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
            if let token = KeychainHelper.shared.read(key: .deviceToken)?.trimmingCharacters(in: .whitespacesAndNewlines),
               !token.isEmpty {
                wsReq.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }

            let box = OSAllocatedUnfairLock<GatewayWebSocketTask?>(initialState: nil)
            let ok: Bool = await withCheckedContinuation { cont in
                let settled = OSAllocatedUnfairLock(initialState: false)
                let finish: @Sendable (Bool) -> Void = { result in
                    let should = settled.withLock { done -> Bool in
                        if done { return false }
                        done = true
                        return true
                    }
                    if should { cont.resume(returning: result) }
                }
                let task = GatewayWebSocketTask(
                    request: wsReq,
                    requestTimeout: 15,
                    resourceTimeout: 600,
                    waitsForConnectivity: false,
                    onOpen: { finish(true) },
                    onClose: { finish(false) },
                    onFail: { _ in finish(false) }
                )
                box.withLock { $0 = task }
                task.resume()
                self.connectionQueue.asyncAfter(deadline: .now() + 15.0) {
                    finish(false)
                }
            }
            guard ok, let task = box.withLock({ $0 }) else {
                box.withLock({ $0 })?.cancel()
                return nil
            }
            return task
        }

        var usedBase = primaryBase
        var upstreamMux = await tryOpenMux(primaryBase)
        if upstreamMux == nil,
           let fallback = endpoints.fallbackCloud,
           fallback != primaryBase,
           NetworkTransport.isLanOnlyHost(primaryBase.host ?? "") {
            upstreamMux = await tryOpenMux(fallback)
            if upstreamMux != nil {
                usedBase = fallback
            }
        }
        guard let wsTask = upstreamMux else {
            return false
        }

        let wsID = ObjectIdentifier(wsTask)
        stateLock.withLock { $0.activeWebSockets[wsID] = wsTask }
        defer {
            wsTask.cancel()
            stateLock.withLock { _ = $0.activeWebSockets.removeValue(forKey: wsID) }
        }

        let streamID: UInt32 = 1
        let safeHeaders = Self.filterRPCMuxSidecarHeaders(req.headers)
        let upstreamSSETarget: String
        if let upstreamMountPrefix {
            guard let mapped = Self.mapLocalTargetToUpstream(req.rawTarget, mountPrefix: upstreamMountPrefix) else {
                return false
            }
            upstreamSSETarget = mapped
        } else {
            upstreamSSETarget = req.rawTarget
        }
        guard let openFrame = Self.encodeRPCMuxOpenFrame(
            streamID: streamID,
            method: "GET",
            path: upstreamSSETarget,
            headers: safeHeaders
        ) else {
            return false
        }

        let sentOpen: Bool = await withCheckedContinuation { cont in
            wsTask.send(.data(openFrame)) { err in
                cont.resume(returning: err == nil)
            }
        }
        guard sentOpen else { return false }

        let cancelledLock = OSAllocatedUnfairLock(initialState: false)
        // Watch local socket EOF/close so WebView EventSource.close() cancels upstream sidecar stream promptly.
        let localWatch = Task.detached(priority: .utility) {
            while !cancelledLock.withLock({ $0 }) {
                do {
                    let chunk = try await reader.readChunk()
                    if chunk.isEmpty { break }
                } catch {
                    break
                }
            }
            let shouldCancel = cancelledLock.withLock { done -> Bool in
                if done { return false }
                done = true
                return true
            }
            if shouldCancel {
                wsTask.send(.data(Self.encodeRPCMuxCancelFrame(streamID: streamID))) { _ in }
                wsTask.cancel()
            }
        }
        defer {
            cancelledLock.withLock { $0 = true }
            localWatch.cancel()
        }

        var headWritten = false
        while !cancelledLock.withLock({ $0 }) && stateLock.withLock({ $0.isRunning }) {
            let result: Result<GatewayWebSocketTask.Message, any Error> = await withCheckedContinuation { cont in
                wsTask.receive { res in
                    cont.resume(returning: res)
                }
            }
            let payloadData: Data
            switch result {
            case .success(.data(let d)):
                payloadData = d
            case .success(.string):
                continue
            case .failure:
                if headWritten {
                    try? await sendAll(conn, Data("0\r\n\r\n".utf8))
                }
                return headWritten
            }
            guard payloadData.count >= 5 else { continue }
            let frameType = payloadData[0]
            let frameStreamID = (UInt32(payloadData[1]) << 24)
                | (UInt32(payloadData[2]) << 16)
                | (UInt32(payloadData[3]) << 8)
                | UInt32(payloadData[4])
            guard frameStreamID == streamID else { continue }
            let body = payloadData.subdata(in: 5..<payloadData.count)

            switch frameType {
            case Self.rpcMuxHead:
                guard let obj = try? JSONSerialization.jsonObject(with: body) as? [String: Any] else {
                    return headWritten
                }
                let status = (obj["status"] as? Int) ?? 200
                let rawHeaders = (obj["headers"] as? [String: Any]) ?? [:]
                var head = "HTTP/1.1 \(status) \(Self.reasonPhrase(for: status))\r\n"
                var hasContentType = false
                for (rawName, rawVal) in rawHeaders {
                    guard Self.isValidHTTPHeaderName(rawName) else { continue }
                    let lower = rawName.lowercased()
                    if Self.hopByHopResponseHeaders.contains(lower) || lower == "set-cookie" {
                        continue
                    }
                    if lower == "content-type" { hasContentType = true }
                    let val = Self.sanitizeHTTPHeaderValue(String(describing: rawVal))
                    if lower == "location" {
                        var rewritten = Self.rewriteRedirectLocation(val, upstreamBase: usedBase)
                        if let upstreamMountPrefix {
                            rewritten = Self.stripMountPrefixFromLocation(rewritten, mountPrefix: upstreamMountPrefix)
                        }
                        if !rewritten.isEmpty {
                            head += "Location: \(rewritten)\r\n"
                        }
                        continue
                    }
                    head += "\(rawName): \(val)\r\n"
                }
                if !hasContentType {
                    head += "Content-Type: text/event-stream; charset=utf-8\r\n"
                }
                head += "Transfer-Encoding: chunked\r\n"
                head += "Cache-Control: no-cache\r\n"
                head += "Connection: close\r\n\r\n"
                do {
                    try await sendAll(conn, Data(head.utf8))
                    headWritten = true
                } catch {
                    return true
                }

            case Self.rpcMuxChunk:
                guard headWritten, !body.isEmpty else { continue }
                var chunk = Data("\(String(body.count, radix: 16))\r\n".utf8)
                chunk.append(body)
                chunk.append(Data("\r\n".utf8))
                do {
                    try await sendAll(conn, chunk)
                } catch {
                    return true
                }

            case Self.rpcMuxEnd:
                if headWritten {
                    try? await sendAll(conn, Data("0\r\n\r\n".utf8))
                    return true
                }
                return false

            case Self.rpcMuxErr:
                if headWritten {
                    try? await sendAll(conn, Data("0\r\n\r\n".utf8))
                    return true
                }
                // Upstream rpc-mux rejected before headers (e.g. older gateway) -> allow fallback to HTTP forward.
                return false

            default:
                continue
            }
        }
        return headWritten
    }

    // MARK: - HTTP Parsing & Wire Helpers

    private func readHTTPRequest(reader: ConnectionReader) async throws -> ParsedHTTPRequest? {
        let delimiter = Data("\r\n\r\n".utf8)
        guard let headData = try await reader.readUntil(delimiter, maxBytes: Self.maxHeaderBytes) else {
            return nil
        }
        guard let headText = String(data: headData, encoding: .isoLatin1) else {
            throw URLError(.cannotParseResponse)
        }
        let lines = headText.components(separatedBy: "\r\n").filter { !$0.isEmpty }
        guard let reqLine = lines.first else { return nil }
        let parts = reqLine.split(separator: " ", omittingEmptySubsequences: true)
        guard parts.count >= 2 else { throw URLError(.cannotParseResponse) }
        let method = String(parts[0])
        let rawTarget = String(parts[1])
        guard !rawTarget.contains("#") else { throw URLError(.badURL) }
        let path: String
        let rawQuery: String?
        if let qIdx = rawTarget.firstIndex(of: "?") {
            path = String(rawTarget[..<qIdx])
            rawQuery = String(rawTarget[rawTarget.index(after: qIdx)...])
        } else {
            path = rawTarget
            rawQuery = nil
        }

        var headers: [String: [String]] = [:]
        for line in lines.dropFirst() {
            guard let colon = line.firstIndex(of: ":") else { continue }
            let k = line[..<colon].trimmingCharacters(in: .whitespaces).lowercased()
            let v = line[line.index(after: colon)...].trimmingCharacters(in: .whitespaces)
            headers[k, default: []].append(v)
        }

        let body: Data
        let teValues = headers["transfer-encoding"] ?? []
        let clValues = headers["content-length"] ?? []
        if !teValues.isEmpty {
            // RFC 9112 §6.3: reject ambiguous requests carrying both Transfer-Encoding and Content-Length.
            guard clValues.isEmpty else {
                throw URLError(.cannotParseResponse)
            }
            let joinedTE = teValues.joined(separator: ",").lowercased()
            let codings = joinedTE.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
            guard codings == ["chunked"] else {
                throw URLError(.cannotParseResponse)
            }
            body = try await readChunkedBody(reader: reader)
        } else if !clValues.isEmpty {
            let cl = try HTTP11Codec.validatedContentLength(values: clValues, maxBytes: Self.maxRequestBodyBytes)
            body = cl > 0 ? try await reader.readExact(cl) : Data()
        } else {
            body = Data()
        }

        return ParsedHTTPRequest(
            method: method,
            rawTarget: rawTarget,
            path: path,
            rawQuery: rawQuery,
            headers: headers,
            body: body
        )
    }

    private func readChunkedBody(reader: ConnectionReader) async throws -> Data {
        let crlf = Data("\r\n".utf8)
        var out = Data()
        while true {
            guard let sizeData = try await reader.readUntil(crlf, maxBytes: 1024),
                  let sizeLine = String(data: sizeData, encoding: .ascii) else {
                throw URLError(.cannotParseResponse)
            }
            let hex = sizeLine.split(separator: ";").first.map(String.init)?.trimmingCharacters(in: .whitespaces) ?? ""
            guard !hex.isEmpty,
                  hex.unicodeScalars.allSatisfy({
                      ($0.value >= 0x30 && $0.value <= 0x39)
                          || ($0.value >= 0x41 && $0.value <= 0x46)
                          || ($0.value >= 0x61 && $0.value <= 0x66)
                  }),
                  let chunkLen = Int(hex, radix: 16),
                  chunkLen >= 0 else {
                throw URLError(.cannotParseResponse)
            }
            if chunkLen == 0 {
                // Consume trailer lines until blank CRLF (strictly bounded to prevent trailer-flood DoS).
                let maxTrailerLines = 64
                var trailerCount = 0
                while let trailer = try await reader.readUntil(crlf, maxBytes: 4096) {
                    if trailer.isEmpty { break }
                    trailerCount += 1
                    if trailerCount > maxTrailerLines {
                        throw URLError(.cannotParseResponse)
                    }
                }
                break
            }
            try HTTP11Codec.validateNextChunkLength(chunkLen, currentTotal: out.count, maxBytes: Self.maxRequestBodyBytes)
            let chunk = try await reader.readExact(chunkLen)
            out.append(chunk)
            let terminator = try await reader.readExact(2)
            guard terminator == crlf else {
                throw URLError(.cannotParseResponse)
            }
        }
        return out
    }

    private func sendAll(_ conn: NWConnection, _ data: Data) async throws {
        try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
            conn.send(content: data, completion: .contentProcessed { err in
                if let err {
                    cont.resume(throwing: err)
                } else {
                    cont.resume()
                }
            })
        }
    }

    private func sendSimpleResponse(_ conn: NWConnection, status: Int, reason: String, body: String) async {
        let bodyData = Data(body.utf8)
        let head =
            "HTTP/1.1 \(status) \(reason)\r\n" +
            "Content-Type: text/plain; charset=utf-8\r\n" +
            "Content-Length: \(bodyData.count)\r\n" +
            "Cache-Control: no-store\r\n" +
            "Connection: close\r\n\r\n"
        var wire = Data(head.utf8)
        wire.append(bodyData)
        try? await sendAll(conn, wire)
    }

    // MARK: - Pure Protocol & Security Helpers

    private struct WSFrame {
        let fin: Bool
        let opcode: UInt8
        let payload: Data
    }

    private static func readClientWSFrame(reader: ConnectionReader) async throws -> WSFrame? {
        let head: Data
        do {
            head = try await reader.readExact(2)
        } catch {
            return nil
        }
        let b0 = head[0]
        let b1 = head[1]
        let fin = (b0 & 0x80) != 0
        let opcode = b0 & 0x0F
        let masked = (b1 & 0x80) != 0
        var payloadLen = UInt64(b1 & 0x7F)
        if payloadLen == 126 {
            let ext = try await reader.readExact(2)
            payloadLen = (UInt64(ext[0]) << 8) | UInt64(ext[1])
        } else if payloadLen == 127 {
            let ext = try await reader.readExact(8)
            var acc: UInt64 = 0
            for b in ext { acc = (acc << 8) | UInt64(b) }
            payloadLen = acc
        }
        guard payloadLen <= UInt64(maxWSFrameBytes) else {
            throw URLError(.dataLengthExceedsMaximum)
        }
        let maskKey = masked ? try await reader.readExact(4) : nil
        var payload = payloadLen > 0 ? try await reader.readExact(Int(payloadLen)) : Data()
        if let maskKey, !payload.isEmpty {
            let maskBytes = [UInt8](maskKey)
            payload.withUnsafeMutableBytes { ptr in
                guard let base = ptr.baseAddress?.assumingMemoryBound(to: UInt8.self) else { return }
                for i in 0..<ptr.count {
                    base[i] ^= maskBytes[i & 3]
                }
            }
        }
        return WSFrame(fin: fin, opcode: opcode, payload: payload)
    }

    static func encodeServerWSFrame(opcode: UInt8, payload: Data, fin: Bool = true) -> Data {
        var out = Data()
        out.append((fin ? 0x80 : 0x00) | (opcode & 0x0F))
        let len = payload.count
        if len <= 125 {
            out.append(UInt8(len))
        } else if len <= 65535 {
            out.append(126)
            out.append(UInt8((len >> 8) & 0xFF))
            out.append(UInt8(len & 0xFF))
        } else {
            out.append(127)
            let u = UInt64(len)
            for shift in stride(from: 56, through: 0, by: -8) {
                out.append(UInt8((u >> shift) & 0xFF))
            }
        }
        out.append(payload)
        return out
    }

    static func computeWebSocketAccept(clientKey: String) -> String {
        let digest = Insecure.SHA1.hash(data: Data((clientKey.trimmingCharacters(in: .whitespacesAndNewlines) + wsGUID).utf8))
        return Data(digest).base64EncodedString()
    }

    static func generateSecretHex() -> String {
        var bytes = [UInt8](repeating: 0, count: 32)
        let status = SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes)
        if status != errSecSuccess {
            for i in bytes.indices { bytes[i] = UInt8.random(in: 0...255) }
        }
        return bytes.map { String(format: "%02x", $0) }.joined()
    }

    static func constantTimeEquals(_ a: String?, _ b: String?) -> Bool {
        guard let a, let b, !a.isEmpty, !b.isEmpty else { return false }
        let ab = [UInt8](a.utf8)
        let bb = [UInt8](b.utf8)
        guard ab.count == bb.count else { return false }
        var diff: UInt8 = 0
        for i in 0..<ab.count {
            diff |= ab[i] ^ bb[i]
        }
        return diff == 0
    }

    static func isValidLoopbackHostHeader(_ hostHeader: String?, expectedPort: UInt16) -> Bool {
        guard expectedPort > 0, let hostHeader else { return false }
        return hostHeader.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "127.0.0.1:\(expectedPort)"
    }

    static func isValidLoopbackOriginHeader(_ originHeader: String?, expectedPort: UInt16) -> Bool {
        guard expectedPort > 0, let originHeader else { return false }
        return originHeader.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "http://127.0.0.1:\(expectedPort)"
    }

    static func extractCookieValue(_ cookieHeader: String?, name: String) -> String? {
        guard let cookieHeader, !cookieHeader.isEmpty else { return nil }
        for part in cookieHeader.split(separator: ";") {
            let trimmed = part.trimmingCharacters(in: .whitespaces)
            guard let eq = trimmed.firstIndex(of: "=") else { continue }
            let k = trimmed[..<eq].trimmingCharacters(in: .whitespaces)
            if k == name {
                return trimmed[trimmed.index(after: eq)...].trimmingCharacters(in: .whitespaces)
            }
        }
        return nil
    }

    static func stripLoopbackCookieAndEnsureDesktop(_ cookieHeader: String?) -> String {
        stripLoopbackCookie(cookieHeader, injectDesktopCookies: true)
    }

    static func stripLoopbackCookie(_ cookieHeader: String?, injectDesktopCookies: Bool) -> String {
        var kept: [String] = []
        var hasViewMode = false
        var hasEmbed = false
        if let cookieHeader, !cookieHeader.isEmpty {
            for part in cookieHeader.split(separator: ";") {
                let trimmed = part.trimmingCharacters(in: .whitespaces)
                if trimmed.isEmpty { continue }
                let key = trimmed.firstIndex(of: "=").map { String(trimmed[..<$0]).trimmingCharacters(in: .whitespaces) } ?? trimmed
                if key == sessionCookieName { continue }
                if injectDesktopCookies && key == "agy_view_mode" {
                    kept.append("agy_view_mode=desktop")
                    hasViewMode = true
                    continue
                }
                if injectDesktopCookies && key == "mgy_app_embed" {
                    kept.append("mgy_app_embed=1")
                    hasEmbed = true
                    continue
                }
                kept.append(trimmed)
            }
        }
        if injectDesktopCookies {
            if !hasViewMode { kept.append("agy_view_mode=desktop") }
            if !hasEmbed { kept.append("mgy_app_embed=1") }
        }
        return kept.joined(separator: "; ")
    }

    static func isPathAllowedByScope(_ rawPath: String, allowedPrefix: String?) -> Bool {
        guard let allowedPrefix, !allowedPrefix.isEmpty else { return true }
        let pathOnly: String = {
            if let qIdx = rawPath.firstIndex(where: { $0 == "?" || $0 == "#" }) {
                return String(rawPath[..<qIdx])
            }
            return rawPath
        }()
        if pathOnly.isEmpty || !pathOnly.hasPrefix("/") || pathOnly.hasPrefix("//") || pathOnly.contains("//") {
            return false
        }
        if pathOnly.contains("\\") || pathOnly.contains("\r") || pathOnly.contains("\n") || pathOnly.contains("\0") {
            return false
        }
        let lower = pathOnly.lowercased()
        if lower.contains("%2e") || lower.contains("%2f") || lower.contains("%5c") || lower.contains("%00") {
            return false
        }
        let segments = pathOnly.split(separator: "/", omittingEmptySubsequences: false)
        for seg in segments {
            if seg == ".." || seg == "." {
                return false
            }
        }
        let normalizedPrefix = "/" + allowedPrefix.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        return pathOnly == normalizedPrefix || pathOnly.hasPrefix(normalizedPrefix + "/")
    }

    static func sanitizeScopedBootstrapTarget(_ raw: String?, allowedPrefix: String?) -> String? {
        let t = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if t.isEmpty || !t.hasPrefix("/") || t.hasPrefix("//") || t.contains("\\") || HTTP11Codec.containsASCIIControlCharacter(t) {
            return nil
        }
        guard isPathAllowedByScope(t, allowedPrefix: allowedPrefix) else {
            return nil
        }
        return t
    }

    static func isSafeRootMountedPath(_ rawPath: String) -> Bool {
        let pathOnly: String = {
            if let qIdx = rawPath.firstIndex(where: { $0 == "?" || $0 == "#" }) {
                return String(rawPath[..<qIdx])
            }
            return rawPath
        }()
        if pathOnly.isEmpty || !pathOnly.hasPrefix("/") || pathOnly.hasPrefix("//") {
            return false
        }
        if pathOnly.contains("\\") || pathOnly.contains("\r") || pathOnly.contains("\n") || pathOnly.contains("\0") {
            return false
        }
        let lower = pathOnly.lowercased()
        if lower.contains("%2e") || lower.contains("%5c") || lower.contains("%00") {
            return false
        }
        let segments = pathOnly.split(separator: "/", omittingEmptySubsequences: false)
        for seg in segments {
            if seg == ".." || seg == "." {
                return false
            }
        }
        return true
    }

    static func sanitizeRootBootstrapTarget(_ raw: String?, mountPrefix: String) -> String? {
        let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let candidate = trimmed.isEmpty ? "/" : trimmed
        guard !candidate.contains("\\"), !HTTP11Codec.containsASCIIControlCharacter(candidate) else {
            return nil
        }
        let stripped = stripMountPrefixFromLocation(candidate, mountPrefix: mountPrefix)
        guard isSafeRootMountedPath(stripped) else {
            return nil
        }
        return stripped
    }

    static func mapLocalTargetToUpstream(_ rawTarget: String, mountPrefix: String) -> String? {
        guard !rawTarget.contains("#"),
              !rawTarget.contains("\r"), !rawTarget.contains("\n"), !rawTarget.contains("\0"), !rawTarget.contains("\\") else {
            return nil
        }
        let pathPart: String
        let queryPart: String
        if let qIdx = rawTarget.firstIndex(of: "?") {
            pathPart = String(rawTarget[..<qIdx])
            queryPart = String(rawTarget[qIdx...])
        } else {
            pathPart = rawTarget
            queryPart = ""
        }
        guard isSafeRootMountedPath(pathPart) else { return nil }
        // Collapse repeated internal slashes (e.g. Vite /@fs//...) so upstream canonical path checks pass.
        var collapsed = ""
        collapsed.reserveCapacity(pathPart.count)
        var prevSlash = false
        for ch in pathPart {
            if ch == "/" {
                if !prevSlash { collapsed.append(ch) }
                prevSlash = true
            } else {
                collapsed.append(ch)
                prevSlash = false
            }
        }
        guard isSafeRootMountedPath(collapsed) else { return nil }
        let normMount = "/" + mountPrefix.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let mappedPath: String
        if collapsed == normMount || collapsed.hasPrefix(normMount + "/") {
            // Backward compatibility: older gateways without root-mount support still emit prefixed links.
            mappedPath = collapsed
        } else {
            mappedPath = normMount + collapsed
        }
        guard mappedPath == normMount || mappedPath.hasPrefix(normMount + "/"),
              !mappedPath.contains("//") else {
            return nil
        }
        return mappedPath + queryPart
    }

    static func stripMountPrefixFromLocation(_ location: String, mountPrefix: String) -> String {
        let clean = Self.sanitizeHTTPHeaderValue(location).trimmingCharacters(in: .whitespacesAndNewlines)
        guard clean.hasPrefix("/"), !clean.hasPrefix("//") else { return clean }
        let normMount = "/" + mountPrefix.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        if clean == normMount {
            return "/"
        }
        if clean.hasPrefix(normMount + "/") {
            let rest = String(clean.dropFirst(normMount.count))
            return rest.isEmpty ? "/" : rest
        }
        if clean.hasPrefix(normMount + "?") || clean.hasPrefix(normMount + "#") {
            return "/" + String(clean.dropFirst(normMount.count))
        }
        return clean
    }

    static func isReservedGatewayCookieName(_ name: String) -> Bool {
        let lower = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if lower.isEmpty { return true }
        return lower == sessionCookieName
            || lower == "csrftoken"
            || lower == "csrf_token"
            || lower.hasPrefix("agy_")
            || lower.hasPrefix("mgy_")
    }

    static func parseUpstreamSetCookiesHeader(_ rawValue: String) -> [String] {
        guard let data = rawValue.data(using: .utf8),
              let arr = try? JSONSerialization.jsonObject(with: data) as? [String] else {
            return []
        }
        return Array(arr.prefix(16))
    }

    private static func redactedLogPath(_ path: String) -> String {
        let trimmed = path.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.count > 120 ? String(trimmed.prefix(120)) + "…" : trimmed
    }

    static func extractSafeDiagnosticErrorCode(headers: [AnyHashable: Any], data: Data) -> String? {
        func sanitize(_ raw: String?) -> String? {
            guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !trimmed.isEmpty, trimmed.count <= 48 else {
                return nil
            }
            for scalar in trimmed.unicodeScalars {
                let v = scalar.value
                let ok = (v >= 0x30 && v <= 0x39)
                    || (v >= 0x41 && v <= 0x5A)
                    || (v >= 0x61 && v <= 0x7A)
                    || v == 0x5F || v == 0x2D || v == 0x3A
                if !ok { return nil }
            }
            return trimmed
        }
        if let hdrVal = headers.first(where: { String(describing: $0.key).caseInsensitiveCompare("X-Mgy-Error") == .orderedSame })?.value,
           let clean = sanitize(String(describing: hdrVal)) {
            return clean
        }
        if !data.isEmpty,
           let obj = try? JSONSerialization.jsonObject(with: Data(data.prefix(512))) as? [String: Any],
           let code = sanitize(obj["error"] as? String) {
            return code
        }
        return nil
    }

    static func isSidecarEventStreamRequest(method: String, path: String, acceptHeader: String?) -> Bool {
        guard method.uppercased() == "GET",
              (path.hasPrefix("/gateway/sidecar-ui/") || path.hasPrefix("/gateway/dev-preview/")),
              let acceptHeader else {
            return false
        }
        return acceptHeader.lowercased().contains("text/event-stream")
    }

    static func isPrivilegedSidecarBlockedHeader(_ lowerKey: String) -> Bool {
        lowerKey == "x-sidecar-token"
            || lowerKey == "x-codeium-csrf-token"
            || lowerKey == "x-device-token"
            || lowerKey.hasPrefix("x-mgy-")
            || lowerKey.hasPrefix("x-antigravity-")
            || lowerKey.hasPrefix("x-forwarded-")
            || lowerKey.hasPrefix("cf-")
    }

    static func filterRPCMuxSidecarHeaders(_ headers: [String: [String]]) -> [String: String] {
        var out: [String: String] = [:]
        for (rawKey, values) in headers {
            let lk = rawKey.lowercased()
            if lk == "host" || lk == "cookie" || lk == "authorization" ||
                lk == "accept-encoding" || lk == "content-length" ||
                lk == "connection" || lk == "upgrade" ||
                isPrivilegedSidecarBlockedHeader(lk) {
                continue
            }
            let joined = values.map { sanitizeHTTPHeaderValue($0) }.filter { !$0.isEmpty }.joined(separator: ", ")
            if !joined.isEmpty {
                out[rawKey] = joined
            }
        }
        return out
    }

    static func encodeRPCMuxOpenFrame(streamID: UInt32, method: String, path: String, headers: [String: String]) -> Data? {
        let metaObj: [String: Any] = [
            "method": method,
            "path": path,
            "headers": headers
        ]
        guard let metaJSON = try? JSONSerialization.data(withJSONObject: metaObj) else {
            return nil
        }
        var out = Data(capacity: 9 + metaJSON.count)
        out.append(rpcMuxOpen)
        var beID = streamID.bigEndian
        withUnsafeBytes(of: &beID) { out.append(contentsOf: $0) }
        var beLen = UInt32(metaJSON.count).bigEndian
        withUnsafeBytes(of: &beLen) { out.append(contentsOf: $0) }
        out.append(metaJSON)
        return out
    }

    static func encodeRPCMuxCancelFrame(streamID: UInt32) -> Data {
        var out = Data(capacity: 5)
        out.append(rpcMuxCancel)
        var beID = streamID.bigEndian
        withUnsafeBytes(of: &beID) { out.append(contentsOf: $0) }
        return out
    }

    private static let setCookieSplitRegex: NSRegularExpression? = try? NSRegularExpression(
        pattern: "(?<!(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun)),\\s*(?=[A-Za-z0-9_.-]+=)",
        options: []
    )

    /// Validates an HTTP header field name against RFC 7230 `token` (`1*tchar`) to prevent
    /// CRLF injection / HTTP response splitting when serializing upstream headers onto the loopback socket.
    static func isValidHTTPHeaderName(_ name: String) -> Bool {
        guard !name.isEmpty else { return false }
        for scalar in name.unicodeScalars {
            guard scalar.isASCII else { return false }
            let c = scalar.value
            let isAlphaNum = (c >= 0x30 && c <= 0x39) || (c >= 0x41 && c <= 0x5A) || (c >= 0x61 && c <= 0x7A)
            if isAlphaNum { continue }
            switch c {
            case 0x21, 0x23, 0x24, 0x25, 0x26, 0x27, 0x2A, 0x2B, 0x2D, 0x2E,
                 0x5E, 0x5F, 0x60, 0x7C, 0x7E: // ! # $ % & ' * + - . ^ _ ` | ~
                continue
            default:
                return false
            }
        }
        return true
    }

    /// Strips CR, LF, NUL, and non-HTAB ASCII control characters from an HTTP header field value.
    static func sanitizeHTTPHeaderValue(_ value: String) -> String {
        guard value.unicodeScalars.contains(where: { ($0.value < 0x20 && $0.value != 0x09) || $0.value == 0x7F }) else {
            return value
        }
        var out = String.UnicodeScalarView()
        out.reserveCapacity(value.unicodeScalars.count)
        for scalar in value.unicodeScalars {
            let v = scalar.value
            if (v < 0x20 && v != 0x09) || v == 0x7F {
                continue
            }
            out.append(scalar)
        }
        return String(out)
    }

    static func splitSetCookieHeader(_ raw: String) -> [String] {
        // HTTPURLResponse coalesces multiple Set-Cookie headers with ", ", while Expires contains ", " (e.g. "Thu, 01 Jan ...").
        // Split only on commas not immediately preceded by a 3-letter weekday abbreviation.
        guard let regex = Self.setCookieSplitRegex else {
            return [raw]
        }
        let ns = raw as NSString
        let matches = regex.matches(in: raw, range: NSRange(location: 0, length: ns.length))
        if matches.isEmpty { return [raw] }
        var out: [String] = []
        var start = 0
        for m in matches {
            let chunk = ns.substring(with: NSRange(location: start, length: m.range.location - start))
            if !chunk.isEmpty { out.append(chunk) }
            start = m.range.location + m.range.length
        }
        let tail = ns.substring(from: start)
        if !tail.isEmpty { out.append(tail) }
        return out
    }

    static func sanitizeSetCookieForLoopback(_ rawSetCookie: String, rejectReservedGatewayCookies: Bool = false) -> String? {
        let trimmed = Self.sanitizeHTTPHeaderValue(rawSetCookie).trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let parts = trimmed.split(separator: ";").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
        guard let first = parts.first, let eq = first.firstIndex(of: "=") else { return nil }
        let name = String(first[..<eq]).trimmingCharacters(in: .whitespaces)
        if name == sessionCookieName { return nil }
        if rejectReservedGatewayCookies && isReservedGatewayCookieName(name) { return nil }
        var rebuilt: [String] = [first]
        for attr in parts.dropFirst() {
            let lower = attr.lowercased()
            if lower == "secure" || lower.hasPrefix("domain=") { continue }
            rebuilt.append(attr)
        }
        return rebuilt.joined(separator: "; ")
    }

    static func sanitizeBootstrapTarget(_ raw: String?) -> String {
        let t = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if t.isEmpty || !t.hasPrefix("/") || t.hasPrefix("//") || t.contains("\\") || HTTP11Codec.containsASCIIControlCharacter(t) {
            return "/?view=desktop&embed=app"
        }
        return t
    }

    static func rewriteRedirectLocation(_ location: String, upstreamBase: URL) -> String {
        let clean = Self.sanitizeHTTPHeaderValue(location).trimmingCharacters(in: .whitespacesAndNewlines)
        if clean.isEmpty || (clean.hasPrefix("/") && !clean.hasPrefix("//")) { return clean }
        guard let locURL = URL(string: clean),
              locURL.scheme?.lowercased() == upstreamBase.scheme?.lowercased(),
              locURL.host?.lowercased() == upstreamBase.host?.lowercased() else {
            return clean
        }
        let locPort = locURL.port ?? (locURL.scheme?.lowercased() == "https" ? 443 : 80)
        let upPort = upstreamBase.port ?? (upstreamBase.scheme?.lowercased() == "https" ? 443 : 80)
        guard locPort == upPort else { return clean }
        let path = locURL.path.isEmpty ? "/" : locURL.path
        let query = locURL.query.map { "?\($0)" } ?? ""
        let frag = locURL.fragment.map { "#\($0)" } ?? ""
        return Self.sanitizeHTTPHeaderValue("\(path)\(query)\(frag)")
    }

    static func parseQueryParams(_ rawQuery: String?) -> [String: String] {
        HTTP11Codec.safeParseQueryParams(rawQuery)
    }

    static func desktopLangQueryParam(_ appLangPref: String) -> String {
        switch appLangPref.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "zh", "zh-cn", "zh-hans": return "zh"
        case "zh-hant", "zh-tw", "zh-hk": return "zh-Hant"
        case "pt-br", "pt_br": return "pt-BR"
        case "en", "ja", "tr", "vi", "ko", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms":
            return appLangPref.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        case "", "system", "auto":
            return desktopLangParam(for: AppUILanguage.current)
        default:
            return "auto"
        }
    }

    private static func desktopLangParam(for uiLang: AppUILanguage) -> String {
        switch uiLang {
        case .zhHans: return "zh"
        case .zhHant: return "zh-Hant"
        case .ptBR: return "pt-BR"
        case .en, .ja, .tr, .vi, .ko, .ru, .es, .de, .fr, .id, .th, .it, .pl, .ar, .uk, .he, .ms:
            return uiLang.rawValue
        }
    }

    private static func buildUpstreamURL(base: URL, rawTarget: String) -> URL? {
        let baseStr = base.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let target = rawTarget.hasPrefix("/") ? rawTarget : "/\(rawTarget)"
        return URL(string: "\(baseStr)\(target)")
    }

    private static func buildUpstreamWSURL(base: URL, rawTarget: String) -> URL? {
        guard var comps = URLComponents(url: base, resolvingAgainstBaseURL: false) else { return nil }
        switch comps.scheme?.lowercased() {
        case "https": comps.scheme = "wss"
        case "http": comps.scheme = "ws"
        default: break
        }
        comps.path = ""
        comps.query = nil
        comps.fragment = nil
        guard let wsBase = comps.string?.trimmingCharacters(in: CharacterSet(charactersIn: "/")) else { return nil }
        let target = rawTarget.hasPrefix("/") ? rawTarget : "/\(rawTarget)"
        return URL(string: "\(wsBase)\(target)")
    }

    private static func reasonPhrase(for code: Int) -> String {
        switch code {
        case 200: return "OK"
        case 201: return "Created"
        case 204: return "No Content"
        case 301: return "Moved Permanently"
        case 302: return "Found"
        case 304: return "Not Modified"
        case 400: return "Bad Request"
        case 401: return "Unauthorized"
        case 403: return "Forbidden"
        case 404: return "Not Found"
        case 409: return "Conflict"
        case 500: return "Internal Server Error"
        case 502: return "Bad Gateway"
        case 503: return "Service Unavailable"
        default: return "Status"
        }
    }
}

private nonisolated extension String {
    var nilIfEmpty: String? {
        isEmpty ? nil : self
    }
}
