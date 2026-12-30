import Foundation
import Network
import os

private nonisolated struct WSOpenPayload: Encodable, Sendable {
    let path: String
    let headers: [String: String]?
    let enc: String?
    let seq: String?
    let ts: Int64
    let id: String
}

/// Unified WebSocket task wrapper that uses `URLSessionWebSocketTask` by default (preserving system
/// proxy support on RFC1918 LAN and HTTPS) and transparently switches to `NWConnection` with
/// `NWProtocolWebSocket` when targeting Tailscale cleartext `ws://` hosts blocked by iOS ATS.
public nonisolated final class GatewayWebSocketTask: @unchecked Sendable {
    public enum Message: Sendable {
        case string(String)
        case data(Data)
    }

    private enum Engine {
        case urlSession(hub: SharedWebSocketSession, task: URLSessionWebSocketTask)
        case nwConnection(connection: NWConnection)
        case failed(any Error)
    }

    private struct E2EEConfig: Sendable {
        let host: String
        let deviceID: String
        let key: Data
        let openPath: String
        let openHeaders: [String: String]
    }

    private final class SendSeqBox: @unchecked Sendable {
        var c2sSeq: UInt64 = 0
        var openFrameSent = false
        var pendingMessages: [(Message, @Sendable ((any Error)?) -> Void)] = []
    }

    private static let maxPendingE2EEMessages = 128

    private let engine: Engine
    private let e2eeConfig: E2EEConfig?
    private let e2eeSendQueue = DispatchQueue(label: "com.multigravity.e2ee.ws.send")
    private let sendSeqBox = SendSeqBox()
    private let stateLock = OSAllocatedUnfairLock(initialState: State())
    private let onOpen: (@Sendable () -> Void)?
    private let onClose: (@Sendable () -> Void)?
    private let onFail: (@Sendable (any Error) -> Void)?
    private let onAuthRejected: (@Sendable () -> Void)?
    private let onRelayUnavailable: (@Sendable () -> Void)?
    private let onRateLimited: (@Sendable (TimeInterval) -> Void)?
    private let initialRateLimitDelay: TimeInterval?
    private let originalHost: String?

    private struct State {
        var didOpen = false
        var didFinish = false
        var isCancelled = false
        var useSeq = false
        var s2cSeq: UInt64 = 0
        var nextPongID: UInt64 = 0
        var pendingPongs: [UInt64: @Sendable ((any Error)?) -> Void] = [:]
        var selectedSubprotocol: String? = nil
    }

    /// Server-negotiated `Sec-WebSocket-Protocol` observed during WebSocket handshake (when available).
    public var negotiatedSubprotocol: String? {
        stateLock.withLock { $0.selectedSubprotocol }
    }

    private func failPendingPongs(with error: any Error) {
        let handlers = stateLock.withLock { st -> [@Sendable ((any Error)?) -> Void] in
            let list = Array(st.pendingPongs.values)
            st.pendingPongs.removeAll()
            return list
        }
        for h in handlers {
            h(error)
        }
    }

    public init(
        request: URLRequest,
        requestTimeout: TimeInterval = 15,
        resourceTimeout: TimeInterval = 600,
        waitsForConnectivity: Bool = false,
        onOpen: (@Sendable () -> Void)? = nil,
        onClose: (@Sendable () -> Void)? = nil,
        onFail: (@Sendable (any Error) -> Void)? = nil,
        onAuthRejected: (@Sendable () -> Void)? = nil,
        onRelayUnavailable: (@Sendable () -> Void)? = nil,
        onRateLimited: (@Sendable (TimeInterval) -> Void)? = nil
    ) {
        self.onOpen = onOpen
        self.onClose = onClose
        self.onFail = onFail
        self.onAuthRejected = onAuthRejected
        self.onRelayUnavailable = onRelayUnavailable
        self.onRateLimited = onRateLimited
        self.originalHost = request.url?.host

        var effectiveRequest = request
        var resolvedE2EE: E2EEConfig? = nil

        if let rawURL = request.url {
            if rawURL.user != nil || rawURL.password != nil {
                self.e2eeConfig = nil
                self.initialRateLimitDelay = nil
                self.engine = .failed(URLError(.badURL))
                return
            }
            if GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(rawURL) {
                self.e2eeConfig = nil
                self.initialRateLimitDelay = nil
                self.engine = .failed(CancellationError())
                return
            }
            let rawScheme = rawURL.scheme?.lowercased() ?? ""
            let rawHost = rawURL.host ?? ""
            if (rawScheme == "ws" || rawScheme == "http") && !NetworkTransport.isLocalOrPrivateHost(rawHost) {
                self.e2eeConfig = nil
                self.initialRateLimitDelay = nil
                self.engine = .failed(URLError(.appTransportSecurityRequiresSecureConnection))
                return
            }

            if E2EECrypto.shared.requiresEncryption(url: rawURL) {
                guard let deviceID = E2EECrypto.shared.currentDeviceID,
                      let key = E2EECrypto.shared.currentDeviceKey,
                      !rawHost.isEmpty else {
                    self.e2eeConfig = nil
                    self.initialRateLimitDelay = nil
                    self.engine = .failed(E2EEError.missingCredentials)
                    return
                }
                let remainingCooldown = E2EECrypto.shared.remainingDecryptRateLimit(host: rawHost, deviceID: deviceID)
                if remainingCooldown > 0 {
                    self.e2eeConfig = nil
                    self.initialRateLimitDelay = remainingCooldown
                    self.engine = .failed(URLError(.resourceUnavailable))
                    return
                }
                let rawComps = URLComponents(url: rawURL, resolvingAgainstBaseURL: true)
                let encodedPath = rawComps?.percentEncodedPath ?? ""
                var innerPath = encodedPath.isEmpty ? "/" : (encodedPath.hasPrefix("/") ? encodedPath : "/" + encodedPath)
                if let q = rawComps?.percentEncodedQuery, !q.isEmpty {
                    innerPath += "?\(q)"
                }
                var innerHeaders = request.allHTTPHeaderFields ?? [:]
                for key in Array(innerHeaders.keys) {
                    let lower = key.lowercased()
                    if lower == "cf-access-client-id" || lower == "cf-access-client-secret" {
                        innerHeaders.removeValue(forKey: key)
                    }
                }
                if innerHeaders["Authorization"] == nil && innerHeaders["authorization"] == nil,
                   let tok = KeychainHelper.shared.read(key: .deviceToken), !tok.isEmpty {
                    innerHeaders["Authorization"] = "Bearer \(tok)"
                }
                var outerComps = URLComponents()
                outerComps.scheme = "wss"
                outerComps.host = rawHost
                outerComps.port = rawURL.port
                outerComps.path = "/api/v1/e2ee/ws"
                outerComps.queryItems = [URLQueryItem(name: "d", value: deviceID)]
                guard let outerURL = outerComps.url else {
                    self.e2eeConfig = nil
                    self.initialRateLimitDelay = nil
                    self.engine = .failed(E2EEError.encryptionFailed)
                    return
                }
                resolvedE2EE = E2EEConfig(host: rawHost, deviceID: deviceID, key: key, openPath: innerPath, openHeaders: innerHeaders)
                var outerReq = URLRequest(url: outerURL)
                outerReq.timeoutInterval = request.timeoutInterval
                if let hostHdr = request.value(forHTTPHeaderField: "Host") {
                    outerReq.setValue(hostHdr, forHTTPHeaderField: "Host")
                }
                effectiveRequest = outerReq
            }
        }
        self.e2eeConfig = resolvedE2EE
        self.initialRateLimitDelay = nil

        if let rawURL = effectiveRequest.url, NetworkTransport.requiresCleartextWebSocketATSBypass(rawURL) {
            var comps = URLComponents(url: rawURL, resolvingAgainstBaseURL: true)
            if comps?.scheme?.lowercased() == "http" {
                comps?.scheme = "ws"
            }
            let wsURL = comps?.url ?? rawURL
            let wsOptions = NWProtocolWebSocket.Options()
            wsOptions.autoReplyPing = true
            wsOptions.maximumMessageSize = 16 * 1024 * 1024

            var extraHeaders: [(String, String)] = []
            var subprotocols: [String] = []
            let stripControlChars: (String) -> String = { raw in
                String(raw.unicodeScalars.filter { scalar in
                    let v = scalar.value
                    return v >= 0x20 && v != 0x7F
                })
            }
            let isValidHeaderName: (String) -> Bool = { name in
                guard !name.isEmpty else { return false }
                for scalar in name.unicodeScalars {
                    let v = scalar.value
                    let isToken = (v >= 0x30 && v <= 0x39) || (v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A)
                        || v == 0x2D || v == 0x5F || v == 0x2E
                    if !isToken { return false }
                }
                return true
            }
            if let fields = effectiveRequest.allHTTPHeaderFields {
                for (key, value) in fields {
                    let cleanKey = key.trimmingCharacters(in: .whitespaces)
                    guard isValidHeaderName(cleanKey) else { continue }
                    let lower = cleanKey.lowercased()
                    if lower == "host" || lower == "connection" || lower == "upgrade" ||
                        lower == "sec-websocket-key" || lower == "sec-websocket-version" {
                        continue
                    }
                    let cleanValue = stripControlChars(value)
                    if lower == "sec-websocket-protocol" {
                        let parts = cleanValue.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
                        subprotocols.append(contentsOf: parts)
                    } else {
                        extraHeaders.append((cleanKey, cleanValue))
                    }
                }
            }
            if !subprotocols.isEmpty {
                wsOptions.setSubprotocols(subprotocols)
            }
            if !extraHeaders.isEmpty {
                wsOptions.setAdditionalHeaders(extraHeaders)
            }

            let params = NWParameters.tcp
            params.defaultProtocolStack.applicationProtocols.insert(wsOptions, at: 0)
            let conn = NWConnection(to: .url(wsURL), using: params)
            self.engine = .nwConnection(connection: conn)

            conn.stateUpdateHandler = { [weak self] state in
                guard let self else { return }
                switch state {
                case .ready:
                    let negotiated = (conn.metadata(definition: NWProtocolWebSocket.definition) as? NWProtocolWebSocket.Metadata)?
                        .selectedSubprotocol?
                        .trimmingCharacters(in: .whitespacesAndNewlines)
                    let fire = self.stateLock.withLock { st -> Bool in
                        guard !st.didOpen && !st.isCancelled else { return false }
                        st.didOpen = true
                        if let negotiated, !negotiated.isEmpty {
                            st.selectedSubprotocol = negotiated
                        }
                        return true
                    }
                    if fire {
                        self.onOpen?()
                    }
                case .failed(let error):
                    let fire = self.stateLock.withLock { st -> Bool in
                        guard !st.didFinish && !st.isCancelled else { return false }
                        st.didFinish = true
                        return true
                    }
                    self.failPendingPongs(with: error)
                    if fire {
                        self.onFail?(error)
                    }
                case .cancelled:
                    let fire = self.stateLock.withLock { st -> Bool in
                        guard !st.didFinish && !st.isCancelled else { return false }
                        st.didFinish = true
                        return true
                    }
                    self.failPendingPongs(with: URLError(.cancelled))
                    if fire {
                        self.onClose?()
                    }
                default:
                    break
                }
            }
        } else {
            // Preserve per-task request timeout on the shared URLSession so callers keep their
            // 15s/20s handshake deadlines while reusing TLS session tickets and connections.
            effectiveRequest.timeoutInterval = requestTimeout
            CloudflareAccessAuth.applyHeaders(to: &effectiveRequest)
            let hub = waitsForConnectivity ? SharedWebSocketSession.waiting : SharedWebSocketSession.immediate
            let task = hub.makeWebSocketTask(with: effectiveRequest)
            self.engine = .urlSession(hub: hub, task: task)
            hub.register(taskIdentifier: task.taskIdentifier, owner: self)
        }
    }

    deinit {
        failPendingPongs(with: URLError(.cancelled))
        switch engine {
        case .urlSession(let hub, let task):
            hub.unregister(taskIdentifier: task.taskIdentifier)
            if task.state == .running || task.state == .suspended {
                task.cancel(with: .goingAway, reason: nil)
            }
        case .nwConnection(let connection):
            connection.stateUpdateHandler = nil
            connection.cancel()
        case .failed:
            break
        }
    }

    public func resume() {
        switch engine {
        case .urlSession(_, let task):
            task.resume()
        case .nwConnection(let connection):
            connection.start(queue: DispatchQueue.global(qos: .userInitiated))
        case .failed(let error):
            let retryDelay = initialRateLimitDelay
            DispatchQueue.global(qos: .userInitiated).async { [weak self] in
                if let retryDelay, retryDelay > 0 {
                    self?.onRateLimited?(retryDelay)
                }
                self?.notifySessionFailed(error)
            }
        }
    }

    public func send(_ message: Message, completionHandler: @escaping @Sendable ((any Error)?) -> Void) {
        if let e2ee = e2eeConfig {
            e2eeSendQueue.async { [weak self] in
                guard let self else {
                    completionHandler(URLError(.cancelled))
                    return
                }
                let terminated = self.stateLock.withLock { $0.isCancelled || $0.didFinish }
                if terminated {
                    completionHandler(URLError(.cancelled))
                    return
                }
                // Never transmit encrypted ws-c2s frames ahead of frame0 (ws-open): callers such as
                // AudioDictationManager may enqueue PCM audio while the outer WS handshake is still
                // completing, which otherwise causes the gateway E2EE handler to fail decrypting
                // frame0 and drop the socket with POSIX ENOTCONN ("Socket is not connected").
                if !self.sendSeqBox.openFrameSent {
                    if self.sendSeqBox.pendingMessages.count >= Self.maxPendingE2EEMessages {
                        let dropped = self.sendSeqBox.pendingMessages.removeFirst()
                        dropped.1(URLError(.resourceUnavailable))
                    }
                    self.sendSeqBox.pendingMessages.append((message, completionHandler))
                    return
                }
                self.encryptAndSendOnQueue(message: message, e2ee: e2ee, completionHandler: completionHandler)
            }
            return
        }

        sendRaw(message, completionHandler: completionHandler)
    }

    private func encryptAndSendOnQueue(
        message: Message,
        e2ee: E2EEConfig,
        completionHandler: @escaping @Sendable ((any Error)?) -> Void
    ) {
        let useSeq = stateLock.withLock { $0.useSeq }
        let seq = sendSeqBox.c2sSeq
        var plain = Data()
        switch message {
        case .string(let text):
            plain.append(1) // websocket.TextMessage
            plain.append(Data(text.utf8))
        case .data(let data):
            plain.append(2) // websocket.BinaryMessage
            plain.append(data)
        }
        let aad = useSeq
            ? E2EECrypto.frameSeqAAD(deviceID: e2ee.deviceID, direction: "ws-c2s", seq: seq)
            : E2EECrypto.frameAAD(deviceID: e2ee.deviceID, direction: "ws-c2s")
        let enc: Data
        do {
            enc = try E2EECrypto.encrypt(key: e2ee.key, plaintext: plain, aad: aad)
        } catch {
            completionHandler(error)
            return
        }
        sendSeqBox.c2sSeq &+= 1
        sendRaw(.data(enc), completionHandler: completionHandler)
    }

    private func failPendingE2EEMessages(with error: any Error) {
        guard e2eeConfig != nil else { return }
        e2eeSendQueue.async { [weak self] in
            guard let self, !self.sendSeqBox.pendingMessages.isEmpty else { return }
            let pending = self.sendSeqBox.pendingMessages
            self.sendSeqBox.pendingMessages.removeAll()
            for (_, handler) in pending {
                handler(error)
            }
        }
    }

    private func sendRaw(_ outgoing: Message, completionHandler: @escaping @Sendable ((any Error)?) -> Void) {
        switch engine {
        case .urlSession(_, let task):
            switch outgoing {
            case .string(let text):
                task.send(.string(text), completionHandler: completionHandler)
            case .data(let data):
                task.send(.data(data), completionHandler: completionHandler)
            }
        case .nwConnection(let connection):
            switch outgoing {
            case .string(let text):
                let meta = NWProtocolWebSocket.Metadata(opcode: .text)
                let ctx = NWConnection.ContentContext(identifier: "ws-text", metadata: [meta])
                connection.send(content: Data(text.utf8), contentContext: ctx, isComplete: true, completion: .contentProcessed { err in
                    completionHandler(err)
                })
            case .data(let data):
                let meta = NWProtocolWebSocket.Metadata(opcode: .binary)
                let ctx = NWConnection.ContentContext(identifier: "ws-binary", metadata: [meta])
                connection.send(content: data, contentContext: ctx, isComplete: true, completion: .contentProcessed { err in
                    completionHandler(err)
                })
            }
        case .failed(let error):
            completionHandler(error)
        }
    }

    public func receive(completionHandler: @escaping @Sendable (Result<Message, any Error>) -> Void) {
        let e2ee = self.e2eeConfig
        let deliver: @Sendable (Result<Message, any Error>) -> Void = { [weak self] result in
            guard let e2ee else {
                completionHandler(result)
                return
            }
            switch result {
            case .failure(let err):
                completionHandler(.failure(err))
            case .success(let msg):
                guard case .data(let enc) = msg else {
                    completionHandler(.failure(E2EEError.decryptionFailed))
                    return
                }
                guard let self else {
                    completionHandler(.failure(URLError(.cancelled)))
                    return
                }
                let (useSeq, seq) = self.stateLock.withLock { st -> (Bool, UInt64) in
                    let cur = st.s2cSeq
                    st.s2cSeq &+= 1
                    return (st.useSeq, cur)
                }
                let aad = useSeq
                    ? E2EECrypto.frameSeqAAD(deviceID: e2ee.deviceID, direction: "ws-s2c", seq: seq)
                    : E2EECrypto.frameAAD(deviceID: e2ee.deviceID, direction: "ws-s2c")
                do {
                    let plain = try E2EECrypto.decrypt(
                        key: e2ee.key,
                        frame: enc,
                        aad: aad
                    )
                    guard let rawHeader = plain.first else {
                        completionHandler(.failure(E2EEError.decryptionFailed))
                        return
                    }
                    let isCompressed = (rawHeader & 0x80) != 0
                    let msgType = rawHeader & 0x7F
                    let rawPayload = Data(plain.dropFirst())
                    let payload = isCompressed ? try E2EECrypto.inflateRaw(rawPayload, maxBytes: 16 * 1024 * 1024) : rawPayload
                    if msgType == 1 {
                        let text = String(data: payload, encoding: .utf8) ?? ""
                        completionHandler(.success(.string(text)))
                    } else {
                        completionHandler(.success(.data(payload)))
                    }
                } catch {
                    if useSeq && seq == 0 {
                        E2EECrypto.shared.clearHostWSSeqSupport(e2ee.host)
                    }
                    completionHandler(.failure(error))
                }
            }
        }

        switch engine {
        case .urlSession(_, let task):
            task.receive { result in
                switch result {
                case .success(let wsMsg):
                    switch wsMsg {
                    case .string(let str):
                        deliver(.success(.string(str)))
                    case .data(let data):
                        deliver(.success(.data(data)))
                    @unknown default:
                        deliver(.success(.data(Data())))
                    }
                case .failure(let err):
                    deliver(.failure(err))
                }
            }
        case .nwConnection(let connection):
            connection.receiveMessage { [weak self] content, context, isComplete, error in
                if let error {
                    deliver(.failure(error))
                    return
                }
                let meta = context?.protocolMetadata(definition: NWProtocolWebSocket.definition) as? NWProtocolWebSocket.Metadata
                if let opcode = meta?.opcode {
                    switch opcode {
                    case .text:
                        let text = String(data: content ?? Data(), encoding: .utf8) ?? ""
                        deliver(.success(.string(text)))
                        return
                    case .binary:
                        deliver(.success(.data(content ?? Data())))
                        return
                    case .close:
                        if let self {
                            let fire = self.stateLock.withLock { st -> Bool in
                                guard !st.didFinish && !st.isCancelled else { return false }
                                st.didFinish = true
                                return true
                            }
                            self.failPendingPongs(with: URLError(.networkConnectionLost))
                            if fire {
                                self.onClose?()
                            }
                        }
                        deliver(.failure(URLError(.networkConnectionLost)))
                        return
                    case .ping, .pong, .cont:
                        if let self {
                            self.receive(completionHandler: completionHandler)
                        } else {
                            deliver(.failure(URLError(.cancelled)))
                        }
                        return
                    @unknown default:
                        break
                    }
                }
                if let data = content, !data.isEmpty {
                    deliver(.success(.data(data)))
                } else if isComplete {
                    deliver(.failure(URLError(.networkConnectionLost)))
                } else if let self {
                    self.receive(completionHandler: completionHandler)
                } else {
                    deliver(.failure(URLError(.cancelled)))
                }
            }
        case .failed(let error):
            deliver(.failure(error))
        }
    }

    public func sendPing(completionHandler: @escaping @Sendable ((any Error)?) -> Void) {
        switch engine {
        case .urlSession(_, let task):
            task.sendPing(pongReceiveHandler: completionHandler)
        case .nwConnection(let connection):
            let pongID: UInt64? = stateLock.withLock { st in
                guard !st.isCancelled && !st.didFinish else { return nil }
                st.nextPongID &+= 1
                let id = st.nextPongID
                st.pendingPongs[id] = completionHandler
                return id
            }
            guard let pongID else {
                completionHandler(URLError(.cancelled))
                return
            }
            let completeOnce: @Sendable ((any Error)?) -> Void = { [weak self] err in
                guard let self else { return }
                let handler = self.stateLock.withLock { st in
                    st.pendingPongs.removeValue(forKey: pongID)
                }
                handler?(err)
            }
            let meta = NWProtocolWebSocket.Metadata(opcode: .ping)
            meta.setPongHandler(DispatchQueue.global(qos: .userInitiated)) { pongErr in
                completeOnce(pongErr)
            }
            let ctx = NWConnection.ContentContext(identifier: "ws-ping", metadata: [meta])
            connection.send(content: Data(), contentContext: ctx, isComplete: true, completion: .contentProcessed { sendErr in
                if let sendErr {
                    completeOnce(sendErr)
                }
            })
        case .failed(let error):
            completionHandler(error)
        }
    }

    public func cancel() {
        stateLock.withLock { st in
            st.isCancelled = true
            st.didFinish = true
        }
        failPendingE2EEMessages(with: URLError(.cancelled))
        failPendingPongs(with: URLError(.cancelled))
        switch engine {
        case .urlSession(let hub, let task):
            hub.unregister(taskIdentifier: task.taskIdentifier)
            task.cancel(with: .normalClosure, reason: nil)
        case .nwConnection(let connection):
            let meta = NWProtocolWebSocket.Metadata(opcode: .close)
            meta.closeCode = .protocolCode(.normalClosure)
            let ctx = NWConnection.ContentContext(identifier: "ws-close", metadata: [meta])
            connection.send(content: nil, contentContext: ctx, isComplete: true, completion: .idempotent)
            connection.cancel()
        case .failed:
            break
        }
    }

    fileprivate func notifySessionOpened(upgradeResponse: HTTPURLResponse? = nil, selectedProtocol: String? = nil) {
        let cleanProto = selectedProtocol?.trimmingCharacters(in: .whitespacesAndNewlines)
        let e2eeRequestedProto: String? = {
            guard let e2ee = e2eeConfig else { return nil }
            for (k, v) in e2ee.openHeaders where k.caseInsensitiveCompare("Sec-WebSocket-Protocol") == .orderedSame {
                let first = v.split(separator: ",").first?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                if !first.isEmpty { return first }
            }
            return nil
        }()
        let fire = stateLock.withLock { st -> Bool in
            guard !st.didOpen && !st.isCancelled else { return false }
            st.didOpen = true
            if let cleanProto, !cleanProto.isEmpty {
                st.selectedSubprotocol = cleanProto
            } else if let e2eeRequestedProto {
                st.selectedSubprotocol = e2eeRequestedProto
            }
            return true
        }
        guard fire else { return }

        if let upgradeResponse {
            let url = upgradeResponse.url ?? originalHost.flatMap { URL(string: "https://\($0)") }
            E2EECrypto.shared.observeServerCapabilities(from: upgradeResponse, url: url)
        }

        if let e2ee = e2eeConfig {
            let useSeq = E2EECrypto.shared.supportsWSSeq(host: e2ee.host)
            stateLock.withLock { $0.useSeq = useSeq }
            e2eeSendQueue.async { [weak self] in
                guard let self else { return }
                do {
                    let openJSON = try JSONEncoder().encode(WSOpenPayload(
                        path: e2ee.openPath,
                        headers: e2ee.openHeaders.isEmpty ? nil : e2ee.openHeaders,
                        enc: "flate",
                        seq: useSeq ? "v1" : nil,
                        ts: E2EECrypto.shared.adjustedTimestampMs(forHost: e2ee.host),
                        id: E2EECrypto.generateRequestID()
                    ))
                    let frame0 = try E2EECrypto.encrypt(
                        key: e2ee.key,
                        plaintext: openJSON,
                        aad: E2EECrypto.frameAAD(deviceID: e2ee.deviceID, direction: "ws-open")
                    )
                    self.sendRaw(.data(frame0)) { [weak self] err in
                        guard let self else { return }
                        if let err {
                            self.notifySessionFailed(err)
                        } else {
                            self.e2eeSendQueue.async { [weak self] in
                                guard let self else { return }
                                let terminated = self.stateLock.withLock { $0.isCancelled || $0.didFinish }
                                if terminated {
                                    let pending = self.sendSeqBox.pendingMessages
                                    self.sendSeqBox.pendingMessages.removeAll()
                                    for (_, handler) in pending {
                                        handler(URLError(.cancelled))
                                    }
                                    return
                                }
                                self.sendSeqBox.openFrameSent = true
                                let pending = self.sendSeqBox.pendingMessages
                                self.sendSeqBox.pendingMessages.removeAll()
                                for (msg, handler) in pending {
                                    self.encryptAndSendOnQueue(message: msg, e2ee: e2ee, completionHandler: handler)
                                }
                                self.onOpen?()
                            }
                        }
                    }
                } catch {
                    self.notifySessionFailed(error)
                }
            }
            return
        }

        onOpen?()
    }

    fileprivate func notifySessionClosed() {
        let fire = stateLock.withLock { st -> Bool in
            guard !st.didFinish && !st.isCancelled else { return false }
            st.didFinish = true
            return true
        }
        failPendingE2EEMessages(with: URLError(.networkConnectionLost))
        if fire {
            onClose?()
        }
    }

    fileprivate func notifySessionFailed(_ error: any Error) {
        let fire = stateLock.withLock { st -> Bool in
            guard !st.didFinish && !st.isCancelled else { return false }
            st.didFinish = true
            return true
        }
        failPendingE2EEMessages(with: error)
        if fire {
            onFail?(error)
        }
    }

    fileprivate func notifyAuthRejected() {
        onAuthRejected?()
    }

    fileprivate func handleHTTPUpgradeResponse(_ httpResp: HTTPURLResponse) {
        let statusCode = httpResp.statusCode
        if CloudflareAccessAuth.isCloudflareAccessRejection(response: httpResp, data: nil) {
            DiagnosticLogStore.shared.record(
                tag: "WS",
                message: "Cloudflare Access rejected WebSocket upgrade (HTTP \(statusCode)) on \(originalHost ?? "?")",
                level: "WARN"
            )
            onRelayUnavailable?()
            return
        }
        if statusCode == 401 || statusCode == 403 {
            onAuthRejected?()
        } else if statusCode == 429,
                  E2EECrypto.isDecryptRateLimitedResponse(statusCode: 429, response: httpResp, data: nil) {
            let retrySec = E2EECrypto.parseRetryAfterSeconds(from: httpResp)
            if let cfg = e2eeConfig {
                E2EECrypto.shared.recordDecryptRateLimit(host: cfg.host, deviceID: cfg.deviceID, retryAfterSeconds: retrySec)
            }
            onRateLimited?(TimeInterval(retrySec))
        } else if statusCode == 426, let host = originalHost, !host.isEmpty, E2EECrypto.shared.isReady {
            E2EECrypto.shared.markHostRequiresE2EE(host)
        } else if statusCode == 502 || statusCode == 503 || statusCode == 530 {
            onRelayUnavailable?()
        }
    }

    private nonisolated final class WeakOwnerBox: @unchecked Sendable {
        weak var owner: GatewayWebSocketTask?
        init(_ owner: GatewayWebSocketTask) {
            self.owner = owner
        }
    }

    /// Process-wide reusable URLSession backing all WebSocket tasks so chat switches and reconnects
    /// reuse TLS session tickets and connection state instead of creating and invalidating a fresh
    /// URLSession per socket. Per-task callbacks are dispatched via `tasksLock`.
    private nonisolated final class SharedWebSocketSession: NSObject, URLSessionWebSocketDelegate, @unchecked Sendable {
        static let immediate = SharedWebSocketSession(waitsForConnectivity: false)
        static let waiting = SharedWebSocketSession(waitsForConnectivity: true)

        private let tasksLock = OSAllocatedUnfairLock(initialState: [Int: WeakOwnerBox]())
        private let sessionLock = OSAllocatedUnfairLock<URLSession?>(initialState: nil)

        private init(waitsForConnectivity: Bool) {
            super.init()
            let config = URLSessionConfiguration.default
            config.timeoutIntervalForRequest = 30
            config.timeoutIntervalForResource = 86_400
            config.httpMaximumConnectionsPerHost = 12
            config.waitsForConnectivity = waitsForConnectivity
            config.httpShouldSetCookies = false
            config.httpCookieAcceptPolicy = .never
            config.httpCookieStorage = nil
            let created = URLSession(configuration: config, delegate: self, delegateQueue: nil)
            sessionLock.withLock { $0 = created }
        }

        private var session: URLSession {
            sessionLock.withLock { $0! }
        }

        func makeWebSocketTask(with request: URLRequest) -> URLSessionWebSocketTask {
            let task = session.webSocketTask(with: request)
            // Align URLSessionWebSocketTask payload ceiling with NWConnection (16 MiB) so large
            // stream init or list delta frames never disconnect at Apple's 1 MiB default.
            task.maximumMessageSize = 16 * 1024 * 1024
            return task
        }

        func register(taskIdentifier: Int, owner: GatewayWebSocketTask) {
            tasksLock.withLock { map in
                map[taskIdentifier] = WeakOwnerBox(owner)
            }
        }

        func unregister(taskIdentifier: Int) {
            tasksLock.withLock { map in
                _ = map.removeValue(forKey: taskIdentifier)
            }
        }

        private func lookupOwner(for task: URLSessionTask) -> GatewayWebSocketTask? {
            tasksLock.withLock { map in
                if let box = map[task.taskIdentifier] {
                    if let owner = box.owner {
                        return owner
                    }
                    map.removeValue(forKey: task.taskIdentifier)
                }
                return nil
            }
        }

        private func removeOwner(for task: URLSessionTask) -> GatewayWebSocketTask? {
            tasksLock.withLock { map in
                map.removeValue(forKey: task.taskIdentifier)?.owner
            }
        }

        func urlSession(
            _ session: URLSession,
            task: URLSessionTask,
            willPerformHTTPRedirection response: HTTPURLResponse,
            newRequest request: URLRequest,
            completionHandler: @escaping (URLRequest?) -> Void
        ) {
            // Never follow 3xx redirects during WebSocket handshakes (prevents wss:// downgrade,
            // cross-origin / inactive-profile pivot, Bearer/ticket leakage, and capability poisoning).
            completionHandler(nil)
        }

        func urlSession(_ session: URLSession, webSocketTask: URLSessionWebSocketTask, didOpenWithProtocol protocol: String?) {
            lookupOwner(for: webSocketTask)?.notifySessionOpened(
                upgradeResponse: webSocketTask.response as? HTTPURLResponse,
                selectedProtocol: `protocol`
            )
        }

        func urlSession(_ session: URLSession, webSocketTask: URLSessionWebSocketTask, didCloseWith closeCode: URLSessionWebSocketTask.CloseCode, reason: Data?) {
            let owner = lookupOwner(for: webSocketTask)
            let reasonText = reason.flatMap { String(data: $0, encoding: .utf8) }
            if let text = reasonText,
               text.hasPrefix("e2ee_replay_clock_skew:"),
               let serverTs = Int64(text.dropFirst("e2ee_replay_clock_skew:".count)),
               let host = owner?.originalHost, !host.isEmpty {
                E2EECrypto.shared.recordClockSkew(host: host, serverTsMs: serverTs)
            }
            if E2EECrypto.isWebSocketE2EEAuthClose(closeCode: closeCode.rawValue, reason: reasonText) {
                owner?.notifyAuthRejected()
            }
            owner?.notifySessionClosed()
        }

        func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: (any Error)?) {
            let owner = removeOwner(for: task)
            if let httpResp = task.response as? HTTPURLResponse {
                owner?.handleHTTPUpgradeResponse(httpResp)
            }
            if let error {
                owner?.notifySessionFailed(error)
            } else {
                owner?.notifySessionClosed()
            }
        }

        func urlSession(
            _ session: URLSession,
            didReceive challenge: URLAuthenticationChallenge,
            completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void
        ) {
            if challenge.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
               let trust = challenge.protectionSpace.serverTrust {
                let host = challenge.protectionSpace.host.lowercased()
                if host == "127.0.0.1" || host == "localhost" || host == "::1" {
                    completionHandler(.useCredential, URLCredential(trust: trust))
                    return
                }
            }
            completionHandler(.performDefaultHandling, nil)
        }
    }
}
