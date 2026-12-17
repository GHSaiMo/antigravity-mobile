import Darwin
import Foundation
import Network
import os
import Security

nonisolated extension NetworkTransport {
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

    func sendCleartextHTTP(_ request: URLRequest) async throws -> (Data, URLResponse) {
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

    struct TimerGateState: @unchecked Sendable {
        var finished = false
        var timeoutWorkItem: DispatchWorkItem?
        var onTimeout: (() -> Void)?
    }

    static func waitUntilReady(_ connection: NWConnection, timeout: TimeInterval) async throws {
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
    
    static func sendAll(_ connection: NWConnection, _ data: Data, timeout: TimeInterval = 30) async throws {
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
    
    static let maxRawResponseBytes = 64 * 1024 * 1024

    static func receiveChunk(_ connection: NWConnection, timeout: TimeInterval) async throws -> Data {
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

    static func receiveHTTPMessage(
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

nonisolated final class TransportRedirectGuardDelegate: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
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

nonisolated final class SharedFileDownloadSession: NSObject, URLSessionDownloadDelegate, @unchecked Sendable {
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

nonisolated final class FileDownloadTaskHandler: @unchecked Sendable {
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
