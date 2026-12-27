import Foundation
import Observation
import os

public enum StreamConnectionStatus: String, Sendable {
    case disconnected
    case connecting
    case connected
    case failed
}

public nonisolated struct StreamUpdatePayload: Decodable, Sendable {
    public let type: String
    public let rev: UInt64?
    public let cascadeId: String
    public let title: String?
    public let status: String?
    public let duration: String?
    public let totalSteps: Int?
    public let totalTools: Int?
    public let totalMessages: Int?
    public let hasMore: Bool?
    public let nextOffset: Int?
    public let workspaceUri: String?
    /// Complete window once `StreamWebSocketClient` has reassembled any `delta` frame (see StreamDeltaReassembler).
    public var messages: [PaginatedMessagesResponse.GatewayMessageItem]?
    public let turnOutline: [TurnOutlineItem]?
    public let isFullSnapshot: Bool?
    public let cascadeConfigRaw: String?
    public let canProceed: Bool?
    public let proceedDismissed: Bool?
    public let errorDismissed: Bool?
    public let interactionDismissed: Bool?
    public let attentionDismissed: Bool?
    public let attentionRev: Int64?
    public let proceedArtifactUri: String?
    public let progressStage: String?
    public let progressPercent: Int?
    public let progressDetail: String?
    public let loadedSteps: Int?
    public let expectedSteps: Int?
    public let bytesLoaded: Int64?
    public let pendingInteraction: PendingInteraction?
    public let queuedMessages: [QueuedMessageItem]?
    public let scheduledMessages: [ScheduledPromptItem]?
    public let queueMode: String?
    public let managedQueueEnabled: Bool?
    public let deliveryStrategy: String?
    public let runningTasks: [RunningTaskItem]?
    public let subagents: [SubagentItem]?
    public let parentConversationId: String?
    public let subagentRole: String?
    public let subagentModel: String?
    public let activeModel: String?
    public let activeModelName: String?
    public let modelDisplayName: String?
    public let desktopActiveModel: String?
    public let desktopActiveModelName: String?
    public let startedAt: String?
    public let hasError: Bool?
    public let error: String?
    public let errorMessage: String?
    /// delta=1 frames: `messages` holds only new/changed items and `messageIds` the full ordered window.
    public let delta: Bool?
    public let messageIds: [String]?
    public let swarm: SwarmBrief?
    public let contextMeter: ContextMeterItem?
    public let suggestedResponses: [String]?
    public let suggestedResponseSource: String?
    public let activeFocus: String?
    public let activeFocusStartedAt: String?
    public let activePlan: StepPlanItem?
    public let branchOrigin: SideQuestionOrigin?
    public let sideQuestions: [SideQuestionCardItem]?
    public let isScheduledTask: Bool?
    public let guestShare: GuestShareState?
    public let ciRuns: [CIRunItem]?
}

/// Off-MainActor actor that owns a single reused `JSONDecoder` and the `delta=1`/`delta=2`
/// `StreamDeltaReassembler` so WebSocket frame parsing & append reconstruction never touch Thread 0.
private actor StreamFrameProcessor {
    enum ProcessedFrame: Sendable {
        case ignored
        case progress(StreamUpdatePayload)
        case noop(rev: UInt64?)
        case retry(StreamUpdatePayload)
        case update(StreamUpdatePayload)
        case resync
        case decodeError(String)
    }

    private let decoder = JSONDecoder()
    private var reassembler = StreamDeltaReassembler<PaginatedMessagesResponse.GatewayMessageItem>(
        idOf: { $0.id },
        merge: { existing, incoming in incoming.mergingDeltaAppend(onto: existing) }
    )
    private var lastProcessedGeneration: UInt64 = 0
    private var lastProcessedCascadeId: String = ""

    func reset() {
        reassembler.reset()
    }

    func process(
        data: Data,
        expectedCascadeId: String,
        generation: UInt64,
        resetOnNewGeneration: Bool
    ) -> ProcessedFrame {
        if lastProcessedCascadeId != expectedCascadeId {
            reassembler.reset()
            lastProcessedCascadeId = expectedCascadeId
            lastProcessedGeneration = generation
        } else if lastProcessedGeneration != generation {
            if resetOnNewGeneration {
                reassembler.reset()
            }
            lastProcessedGeneration = generation
        }
        do {
            var payload = try decoder.decode(StreamUpdatePayload.self, from: data)
            guard payload.cascadeId == expectedCascadeId else {
                return .ignored
            }
            if payload.type == "progress" {
                return .progress(payload)
            }
            if payload.type == "noop" {
                return .noop(rev: payload.rev)
            }
            if payload.type == "retry" {
                _ = reassembler.apply(frameType: payload.type, isDelta: false, messageIds: nil, messages: nil)
                payload.messages = nil
                return .retry(payload)
            }
            switch reassembler.apply(
                frameType: payload.type,
                isDelta: payload.delta ?? false,
                messageIds: payload.messageIds,
                messages: payload.messages
            ) {
            case .messages(let rebuilt):
                payload.messages = rebuilt
                return .update(payload)
            case .resync:
                reassembler.reset()
                return .resync
            }
        } catch {
            return .decodeError("\(error)")
        }
    }
}

@Observable
@MainActor
public final class StreamWebSocketClient {
    public var status: StreamConnectionStatus = .disconnected

    public var onUpdate: ((StreamUpdatePayload) -> Void)?
    public var onProgress: ((StreamUpdatePayload) -> Void)?
    public var onStatusChange: ((StreamConnectionStatus) -> Void)?

    @ObservationIgnored nonisolated(unsafe) private var wsTask: GatewayWebSocketTask?
    private var connectionGeneration: UInt64 = 0
    @ObservationIgnored nonisolated(unsafe) private var reconnectTask: Task<Void, Never>?
    @ObservationIgnored nonisolated(unsafe) private var connectionWatchdogTask: Task<Void, Never>?
    @ObservationIgnored nonisolated(unsafe) private var pingTask: Task<Void, Never>?

    private var activeURL: URL?
    private var activeCascadeId: String?
    private var isIntentionallyClosed: Bool = false
    private var reconnectAttempt: Int = 0
    private var openedAt: Date? = nil
    private var lastStreamRev: UInt64 = 0
    private var revCascadeId: String?
    /// Opt in to `?delta=2` (append-only UTF-16 streaming) with automatic fallback to `delta=1` on mismatch.
    private var useDeltaV2: Bool = true
    @ObservationIgnored private let frameProcessor = StreamFrameProcessor()
    @ObservationIgnored nonisolated(unsafe) private var routeObserver: NSObjectProtocol?

    public init() {
        routeObserver = NotificationCenter.default.addObserver(
            forName: .networkRoutingPreferenceChanged,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor [weak self] in
                guard let self = self else { return }
                if self.activeCascadeId != nil && !self.isIntentionallyClosed {
                    let latestURL = AppSettings.shared.serverURL
                    if latestURL == self.activeURL && (self.status == .connected || self.status == .connecting) {
                        return
                    }
                    print("[StreamWS] Network route changed, reconnecting stream...")
                    self.disconnect(intentional: false)
                    self.startConnection()
                }
            }
        }
    }

    deinit {
        if let observer = routeObserver {
            NotificationCenter.default.removeObserver(observer)
        }
        reconnectTask?.cancel()
        connectionWatchdogTask?.cancel()
        pingTask?.cancel()
        wsTask?.cancel()
    }

    public func connect(baseURL: URL, cascadeId: String, force: Bool = false) {
        let effectiveURL = AppSettings.shared.serverURL ?? baseURL
        if !force && (status == .connected || status == .connecting) && activeCascadeId == cascadeId && activeURL == effectiveURL {
            return
        }

        if revCascadeId != cascadeId {
            lastStreamRev = 0
            revCascadeId = cascadeId
            useDeltaV2 = true
        }

        disconnect(intentional: true)

        self.activeURL = effectiveURL
        self.activeCascadeId = cascadeId
        self.isIntentionallyClosed = false

        startConnection()
    }

    public func reconnect(force: Bool = true) {
        guard let cascadeId = activeCascadeId else { return }
        let effectiveURL = AppSettings.shared.serverURL ?? activeURL
        guard let baseURL = effectiveURL else { return }
        connect(baseURL: baseURL, cascadeId: cascadeId, force: force)
    }

    private func startConnection() {
        guard let cascadeId = activeCascadeId, !isIntentionallyClosed else { return }

        let effectiveURL = AppSettings.shared.serverURL ?? activeURL
        guard let baseURL = effectiveURL else {
            updateStatus(.failed)
            return
        }
        self.activeURL = effectiveURL

        guard var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: true) else {
            updateStatus(.failed)
            return
        }

        let scheme = components.scheme?.lowercased()
        components.scheme = (scheme == "https" || scheme == "wss") ? "wss" : "ws"

        var path = components.path
        if !path.hasSuffix("/") {
            path += "/"
        }
        path += "gateway/cascade/stream"
        components.path = path

        var queryItems = [
            URLQueryItem(name: "cascadeId", value: cascadeId),
            URLQueryItem(name: "client", value: "ios"),
            URLQueryItem(name: "format", value: "messages"),
            URLQueryItem(name: "delta", value: useDeltaV2 ? "2" : "1"),
            URLQueryItem(name: "progress", value: "1"),
            URLQueryItem(name: "retry", value: "1"),
            URLQueryItem(name: "lang", value: DeviceTitleTargetLanguage.current().bcp47Tag)
        ]
        if lastStreamRev > 0 && revCascadeId == cascadeId {
            queryItems.append(URLQueryItem(name: "sinceRev", value: "\(lastStreamRev)"))
        }
        components.queryItems = queryItems

        guard let wsURL = components.url else {
            updateStatus(.failed)
            return
        }

        let hostStr = (wsURL.host ?? "").lowercased()
        if wsURL.scheme?.lowercased() == "ws" && !NetworkTransport.isLocalOrPrivateHost(hostStr) {
            print("[StreamWS] Refusing cleartext ws:// connection to public host: \(hostStr)")
            updateStatus(.failed)
            return
        }

        cleanupCurrentSocket()
        connectionGeneration &+= 1
        let gen = connectionGeneration

        updateStatus(.connecting)

        var request = URLRequest(url: wsURL)
        request.timeoutInterval = 15
        request.cachePolicy = .reloadIgnoringLocalCacheData
        let appVer = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "1.3.0"
        request.setValue("Multigravity/\(appVer) (iOS)", forHTTPHeaderField: "User-Agent")
        request.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
        if CloudflareAnycastAccelerator.isCloudflareTunnelHost(hostStr) {
            request.setValue(hostStr, forHTTPHeaderField: "Host")
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken) ?? AppSettings.shared.deviceToken, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let attemptAuthRejected = OSAllocatedUnfairLock(initialState: false)
        let attemptRateLimitDelay = OSAllocatedUnfairLock<TimeInterval>(initialState: 0)
        let task = GatewayWebSocketTask(
            request: request,
            requestTimeout: 15,
            resourceTimeout: 86_400,
            waitsForConnectivity: false,
            onOpen: { [weak self] in
                Task { @MainActor [weak self] in
                    self?.markSocketOpened(generation: gen)
                }
            },
            onClose: { [weak self] in
                let rejected = attemptAuthRejected.withLock { $0 }
                let retryAfter = attemptRateLimitDelay.withLock { $0 }
                Task { @MainActor [weak self] in
                    guard let self, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
                    if rejected {
                        self.handleAuthRejection()
                        return
                    }
                    print("[StreamWS] Stream connection closed by peer")
                    self.handleConnectionLoss(minDelay: retryAfter)
                }
            },
            onFail: { [weak self] error in
                let rejected = attemptAuthRejected.withLock { $0 }
                let retryAfter = attemptRateLimitDelay.withLock { $0 }
                Task { @MainActor [weak self] in
                    guard let self, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
                    let errDesc = error.localizedDescription
                    print("[StreamWS] Connection failed: \(errDesc)")
                    if rejected {
                        self.handleAuthRejection()
                        return
                    }
                    self.handleConnectionLoss(minDelay: retryAfter)
                }
            },
            onAuthRejected: { [weak self] in
                attemptAuthRejected.withLock { $0 = true }
                Task { @MainActor [weak self] in
                    guard let self, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
                    self.handleAuthRejection()
                }
            },
            onRelayUnavailable: { [weak self] in
                Task { @MainActor [weak self] in
                    guard let self, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
                    await ConnectionManager.shared.probeEndpoints()
                }
            },
            onRateLimited: { retryDelay in
                attemptRateLimitDelay.withLock { $0 = max($0, retryDelay) }
            }
        )
        self.wsTask = task
        task.resume()
        receiveNextMessage(task: task, generation: gen)

        connectionWatchdogTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 10_000_000_000)
            guard let self, !Task.isCancelled, self.connectionGeneration == gen else { return }
            if self.status != .connected && !self.isIntentionallyClosed {
                print("[StreamWS] Connection attempt timed out (10s), triggering retry...")
                self.handleConnectionLoss()
            }
        }
    }

    private func markSocketOpened(generation gen: UInt64) {
        guard self.connectionGeneration == gen, !isIntentionallyClosed else { return }
        connectionWatchdogTask?.cancel()
        connectionWatchdogTask = nil
        if openedAt == nil {
            openedAt = Date()
        }
        if status != .connected {
            updateStatus(.connected)
            startKeepAlivePing(generation: gen)
        }
    }

    private func startKeepAlivePing(generation gen: UInt64) {
        pingTask?.cancel()
        pingTask = Task { [weak self] in
            var isFirstPing = true
            while !Task.isCancelled {
                // First ping after 25s, then 15s + 10s pong-check window = 25s cadence (< Cloudflare 100s WS idle limit).
                let sleepNanos: UInt64 = isFirstPing ? 25_000_000_000 : 15_000_000_000
                isFirstPing = false
                try? await Task.sleep(nanoseconds: sleepNanos)
                guard let self, !Task.isCancelled, self.connectionGeneration == gen, let task = self.wsTask else { break }
                let pongReceived = OSAllocatedUnfairLock(initialState: false)
                task.sendPing { [weak self] error in
                    pongReceived.withLock { $0 = true }
                    if let error {
                        print("[StreamWS] Keep-alive ping error: \(error.localizedDescription)")
                        Task { @MainActor [weak self] in
                            guard let self, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
                            self.handleConnectionLoss()
                        }
                    }
                }
                try? await Task.sleep(nanoseconds: 10_000_000_000)
                guard !Task.isCancelled, self.connectionGeneration == gen, !self.isIntentionallyClosed else { break }
                if !pongReceived.withLock({ $0 }) {
                    print("[StreamWS] Keep-alive ping timed out (10s), triggering reconnect")
                    self.handleConnectionLoss()
                    break
                }
            }
        }
    }

    private func receiveNextMessage(task: GatewayWebSocketTask, generation gen: UInt64) {
        guard connectionGeneration == gen, wsTask === task, !isIntentionallyClosed else { return }
        let processor = frameProcessor
        let expectedCascadeId = activeCascadeId
        let shouldResetIfNewGen = (lastStreamRev == 0)

        task.receive { [weak self, weak task] result in
            switch result {
            case .success(let msg):
                let data: Data
                switch msg {
                case .string(let text):
                    data = Data(text.utf8)
                case .data(let raw):
                    data = raw
                }
                Task.detached(priority: .userInitiated) { [weak self, weak task] in
                    let processed: StreamFrameProcessor.ProcessedFrame?
                    if !data.isEmpty, let cid = expectedCascadeId {
                        processed = await processor.process(
                            data: data,
                            expectedCascadeId: cid,
                            generation: gen,
                            resetOnNewGeneration: shouldResetIfNewGen
                        )
                    } else {
                        processed = nil
                    }
                    await MainActor.run { [weak self, weak task] in
                        guard let self, let task, self.connectionGeneration == gen, self.wsTask === task, !self.isIntentionallyClosed else { return }
                        self.markSocketOpened(generation: gen)
                        if let processed, let cid = self.activeCascadeId, cid == expectedCascadeId {
                            let shouldContinue = self.applyProcessedFrame(processed, expectedCascadeId: cid)
                            if !shouldContinue { return }
                        }
                        if !self.isIntentionallyClosed && self.wsTask === task {
                            self.receiveNextMessage(task: task, generation: gen)
                        }
                    }
                }
            case .failure(let error):
                Task { @MainActor [weak self, weak task] in
                    guard let self, let task, self.connectionGeneration == gen, self.wsTask === task, !self.isIntentionallyClosed else { return }
                    print("[StreamWS] Receive error: \(error.localizedDescription)")
                    self.handleConnectionLoss()
                }
            }
        }
    }

    @discardableResult
    private func applyProcessedFrame(_ processed: StreamFrameProcessor.ProcessedFrame, expectedCascadeId: String) -> Bool {
        switch processed {
        case .ignored:
            return true
        case .progress(let payload):
            reconnectAttempt = 0
            self.onProgress?(payload)
            return true
        case .noop(let rev):
            reconnectAttempt = 0
            if let r = rev, r > 0 {
                lastStreamRev = r
                revCascadeId = expectedCascadeId
            }
            return true
        case .retry(let payload):
            reconnectAttempt = 0
            self.onUpdate?(payload)
            return true
        case .update(let payload):
            reconnectAttempt = 0
            if let r = payload.rev, r > 0 {
                lastStreamRev = r
                revCascadeId = expectedCascadeId
            }
            self.onUpdate?(payload)
            return true
        case .resync:
            print("[StreamWS] Delta baseline mismatch (delta=\(useDeltaV2 ? 2 : 1)), resyncing with delta=1")
            lastStreamRev = 0
            useDeltaV2 = false
            handleConnectionLoss()
            return false
        case .decodeError(let err):
            print("[StreamWS] Payload decoding failed: \(err)")
            return true
        }
    }

    private func handleAuthRejection() {
        isIntentionallyClosed = true
        reconnectTask?.cancel()
        reconnectTask = nil
        updateStatus(.failed)
        cleanupCurrentSocket()
    }

    private func handleConnectionLoss(minDelay: TimeInterval = 0) {
        // Bump generation immediately so simultaneous receive/onFail/onClose callbacks from the same
        // socket drop cannot re-enter handleConnectionLoss() and double-increment reconnectAttempt.
        connectionGeneration &+= 1
        if !isIntentionallyClosed {
            DiagnosticLogStore.shared.record(tag: "StreamWS", message: "Connection lost (attempt=\(reconnectAttempt + 1))", level: "WARN")
        }
        if let opened = openedAt, Date().timeIntervalSince(opened) >= 15.0 {
            reconnectAttempt = 0
        }
        openedAt = nil
        updateStatus(.failed)
        cleanupCurrentSocket()

        guard !isIntentionallyClosed else { return }

        let gen = self.connectionGeneration
        reconnectTask?.cancel()
        reconnectTask = Task { [weak self] in
            guard let self, !Task.isCancelled, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
            self.reconnectAttempt += 1
            let baseDelay = min(2.5 * pow(2.0, Double(min(self.reconnectAttempt - 1, 5))), 60.0)
            let delay = max(baseDelay * Double.random(in: 0.75...1.25), minDelay)
            let delayNano = UInt64(delay * 1_000_000_000)
            try? await Task.sleep(nanoseconds: delayNano)
            guard !Task.isCancelled, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
            await ConnectionManager.shared.probeEndpoints()
            guard !Task.isCancelled, self.connectionGeneration == gen, !self.isIntentionallyClosed else { return }
            print("[StreamWS] Reconnecting to stream... (attempt \(self.reconnectAttempt))")
            self.startConnection()
        }
    }

    private func cleanupCurrentSocket() {
        openedAt = nil
        connectionWatchdogTask?.cancel()
        connectionWatchdogTask = nil
        pingTask?.cancel()
        pingTask = nil
        if let task = wsTask {
            self.wsTask = nil
            task.cancel()
        }
    }

    public func disconnect(intentional: Bool = true) {
        self.isIntentionallyClosed = intentional
        self.reconnectAttempt = 0
        connectionGeneration &+= 1
        reconnectTask?.cancel()
        reconnectTask = nil
        cleanupCurrentSocket()
        updateStatus(.disconnected)
    }

    private func updateStatus(_ newStatus: StreamConnectionStatus) {
        guard self.status != newStatus else { return }
        self.status = newStatus
        self.onStatusChange?(newStatus)
    }
}
