import Foundation
import Observation
import os
import UIKit

/// Listens for conversation-list change hints and gateway heartbeats from `/gateway/events`.
/// Every `hello` (connect/reconnect) and `changed` frame calls `onChange`; the owner then
/// refetches the list through the normal list API. `isConnected` tells the owner when
/// it may relax its own polling and flips back to false as soon as the socket is lost.
///
/// Transport:
/// Routes through `GatewayWebSocketTask`, which transparently:
/// 1. Wraps public relay traffic inside E2EE (`/api/v1/e2ee/ws`, AES-256-GCM) so relay hosts
///    enforcing `HTTP 426 e2ee_required` stay permanently connected.
/// 2. Preserves system Wi-Fi / proxy support via `URLSessionWebSocketTask` for LAN & HTTPS.
/// 3. Switches to `NWConnection` for Tailscale cleartext `ws://` hosts blocked by iOS ATS.
@Observable
@MainActor
public final class ConversationEventsClient {
    public private(set) var isConnected = false
    /// Local time of the last frame received from the gateway (any type).
    public private(set) var lastBeatAt: Date?
    /// Desktop language_server state from the last `hello`/`beat` (`ok` / `down` / `unknown`).
    public private(set) var desktopState: String?
    /// True once a `beat` (or `hello` carrying `desktop`) arrived, i.e. the gateway supports heartbeats.
    public private(set) var supportsBeat = false
    /// Bumped on every heartbeat so the indicator can pulse.
    public private(set) var beatCount = 0
    /// Round-trip hint: `now - server ts` is clock-skew-prone, so it is only shown as a rough latency when small.
    public private(set) var lastServerTS: Int64?
    public private(set) var hasEverConnected = false
    public private(set) var startedAt: Date?
    public private(set) var isStarted = false
    public var onChange: (() -> Void)?
    public var onSummariesDelta: ((SummariesDeltaEvent) -> Void)?
    public var onAccountSwitched: ((AccountSwitchEvent) -> Void)?
    public var onQuotaChanged: ((AccountSwitchEvent) -> Void)?
    public var onAlert: ((GatewayAlertEvent) -> Void)?
    public var onDraftChange: ((DraftChangeEvent) -> Void)?
    public var onUIPreferencesChange: (() -> Void)?
    public var onConversationOrderChange: (() -> Void)?
    public var onConnectionStateChange: ((Bool) -> Void)?
    /// Invoked when the events socket hits relay 502/503 or fails to establish so the owner can
    /// trigger endpoint probing (e.g. fast-switching back to LAN or a healthy relay node).
    public var onNeedRouteProbe: (() -> Void)?

    @ObservationIgnored nonisolated(unsafe) private var runTask: Task<Void, Never>?
    @ObservationIgnored nonisolated(unsafe) private var connectionWatchdogTask: Task<Void, Never>?
    @ObservationIgnored nonisolated(unsafe) private var heartbeatWatchdogTask: Task<Void, Never>?
    @ObservationIgnored nonisolated(unsafe) private var pingTask: Task<Void, Never>?
    @ObservationIgnored nonisolated(unsafe) private var pingTimeoutTask: Task<Void, Never>?
    private var attempt = 0
    private var generation = 0
    private var activePingSeq: UInt64 = 0
    private var completedPingSeq: UInt64 = 0
    private var currentOpenedAt: Date?
    private var currentLastFrameAt: Date?
    private var currentReceivedValidFrame = false
    private var currentAuthRejected = false
    private var currentAttemptNotifiedRouteProbe = false
    private var currentRetryAfterDelay: TimeInterval = 0
    private var baseURLProvider: (() -> URL?)?
    private var lastRev: Int64 = 0
    private var lastRevHost: String?
    private var lastOrderRev: Int64?
    private var lastUIPrefsRev: Int64?
    private var lastDraftsRev: Int64?
    private var lastAccountEpoch: Int64?
    /// Resolves the in-flight `connectOnce` continuation; lets `stop()` end it without polling.
    @ObservationIgnored private var finishCurrent: (@MainActor () -> Void)?
    @ObservationIgnored nonisolated(unsafe) private var currentTask: GatewayWebSocketTask?
    /// Nonisolated cleanup hook so `deinit` can safely resume any suspended `connectOnce` continuation.
    @ObservationIgnored nonisolated private let pendingContinuationCleanup = OSAllocatedUnfairLock<(@Sendable () -> Void)?>(initialState: nil)

    private static let initialHelloTimeout: TimeInterval = 12.0
    private static let heartbeatSilenceTimeout: TimeInterval = 35.0
    private static let watchdogCheckIntervalNs: UInt64 = 5_000_000_000
    private static let pingTimeout: TimeInterval = 10.0

    public init() {}

    deinit {
        let cleanup = pendingContinuationCleanup.withLock { fn -> (@Sendable () -> Void)? in
            let prev = fn
            fn = nil
            return prev
        }
        runTask?.cancel()
        connectionWatchdogTask?.cancel()
        heartbeatWatchdogTask?.cancel()
        pingTask?.cancel()
        pingTimeoutTask?.cancel()
        currentTask?.cancel()
        cleanup?()
    }

    /// Drops the current socket (if any) and reconnects immediately, e.g. from the indicator's "reconnect" button
    /// or after the active gateway route switches.
    public func reconnect(onlyIfStarted: Bool = false) {
        if onlyIfStarted && !isStarted { return }
        guard let provider = baseURLProvider else { return }
        print("[EventsWS] Manual reconnect requested")
        stop()
        start(baseURL: provider)
    }

    /// Foreground check: reconnect right away when the heartbeat has gone stale instead of trusting an old green dot.
    public func reconnectIfStale(maxAge: TimeInterval = 34) {
        guard isStarted else { return }
        if !isConnected {
            print("[EventsWS] Reconnecting because link is currently disconnected")
            reconnect()
            return
        }
        if supportsBeat, let last = lastBeatAt, Date().timeIntervalSince(last) > maxAge {
            print("[EventsWS] Heartbeat stale (>\(maxAge)s), triggering reconnect")
            reconnect()
        }
    }

    /// The indicator state at `now` (see `LinkHealthState`).
    public func linkState(at now: Date = Date()) -> LinkHealthState {
        LinkHealthState.evaluate(
            isStarted: isStarted, isConnected: isConnected, hasEverConnected: hasEverConnected,
            supportsBeat: supportsBeat, lastBeatAt: lastBeatAt, startedAt: startedAt,
            desktopState: desktopState, now: now)
    }

    public func start(baseURL: @escaping () -> URL?) {
        guard runTask == nil else { return }
        isStarted = true
        startedAt = Date()
        baseURLProvider = baseURL
        generation += 1
        let gen = generation
        runTask = Task { [weak self] in
            while !Task.isCancelled {
                guard let self, self.generation == gen else { return }
                self.currentOpenedAt = nil
                self.currentLastFrameAt = nil
                self.currentReceivedValidFrame = false
                self.currentAuthRejected = false
                self.currentAttemptNotifiedRouteProbe = false
                self.currentRetryAfterDelay = 0
                let opened = await self.connectOnce(generation: gen)
                guard !Task.isCancelled, self.generation == gen else { return }
                if self.currentAuthRejected {
                    self.stop()
                    return
                }
                let livedLongEnough: Bool = {
                    guard let t0 = self.currentOpenedAt else { return false }
                    return Date().timeIntervalSince(t0) >= 15.0
                }()
                let wasHealthy = opened && (self.currentReceivedValidFrame || livedLongEnough)
                self.attempt = wasHealthy ? 0 : min(self.attempt + 1, 6)
                if !wasHealthy && !self.currentAttemptNotifiedRouteProbe && (self.attempt == 1 || self.attempt % 2 == 1) {
                    self.onNeedRouteProbe?()
                }
                let baseDelay: Double = wasHealthy ? 1.0 : min(2.5 * pow(2.0, Double(max(self.attempt - 1, 0))), 60.0)
                let delay = max(baseDelay * Double.random(in: 0.75...1.25), self.currentRetryAfterDelay)
                try? await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
            }
        }
    }

    public func stop() {
        let pending = finishCurrent
        finishCurrent = nil
        generation += 1 // invalidates callbacks of the connection being torn down
        runTask?.cancel()
        runTask = nil
        isStarted = false
        attempt = 0
        currentOpenedAt = nil
        currentLastFrameAt = nil
        currentReceivedValidFrame = false
        currentAuthRejected = false
        currentAttemptNotifiedRouteProbe = false
        currentRetryAfterDelay = 0
        tearDown()
        setConnected(false)
        pending?() // resumes the suspended connectOnce so its task can exit
    }

    private func setConnected(_ value: Bool) {
        if isConnected != value {
            isConnected = value
            if value && currentOpenedAt == nil {
                currentOpenedAt = Date()
            }
            print("[EventsWS] Connection state changed: isConnected=\(value)")
            onConnectionStateChange?(value)
        }
    }

    private func tearDown() {
        connectionWatchdogTask?.cancel()
        connectionWatchdogTask = nil
        heartbeatWatchdogTask?.cancel()
        heartbeatWatchdogTask = nil
        pingTask?.cancel()
        pingTask = nil
        pingTimeoutTask?.cancel()
        pingTimeoutTask = nil

        if let task = currentTask {
            currentTask = nil
            task.cancel()
        }
    }

    /// Runs one socket until it ends. Returns true when the handshake succeeded.
    private func connectOnce(generation gen: Int) async -> Bool {
        if DemoGateway.isEnabled {
            return await runDemoHeartbeat(generation: gen)
        }

        guard let baseURL = baseURLProvider?(),
              var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: true) else {
            print("[EventsWS] Invalid or missing baseURL")
            return false
        }

        var path = components.path
        if !path.hasSuffix("/") { path += "/" }
        components.path = path + "gateway/events"

        let hostStr = (components.host ?? "").lowercased()
        if lastRevHost != nil && lastRevHost != hostStr {
            lastRev = 0
            lastOrderRev = nil
            lastUIPrefsRev = nil
            lastDraftsRev = nil
            lastAccountEpoch = nil
        }
        lastRevHost = hostStr

        let deviceLang = DeviceTitleTargetLanguage.current().bcp47Tag
        var queryItems = [
            URLQueryItem(name: "lang", value: deviceLang),
            URLQueryItem(name: "delta", value: "1"),
            URLQueryItem(name: "excludeArchived", value: "1"),
            URLQueryItem(name: "beatSec", value: "15"),
        ]
        if lastRev > 0 {
            queryItems.append(URLQueryItem(name: "sinceRev", value: "\(lastRev)"))
        }
        components.queryItems = queryItems

        let isSecure = components.scheme?.lowercased() == "https" || components.scheme?.lowercased() == "wss"
        if !isSecure && !NetworkTransport.isLocalOrPrivateHost(hostStr) {
            print("[EventsWS] Refusing cleartext ws:// to non-private host")
            return false
        }
        components.scheme = isSecure ? "wss" : "ws"
        guard let wsURL = components.url else { return false }

        var request = URLRequest(url: wsURL)
        request.timeoutInterval = 15
        if CloudflareAnycastAccelerator.isCloudflareTunnelHost(hostStr) {
            request.setValue(hostStr, forHTTPHeaderField: "Host")
        }
        let appVer = (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "1.3.4"
        let buildVer = (Bundle.main.infoDictionary?["CFBundleVersion"] as? String) ?? "0"
        request.setValue("Multigravity/\(appVer) (iPhone; iOS; build \(buildVer))", forHTTPHeaderField: "User-Agent")
        request.setValue(deviceLang, forHTTPHeaderField: "Accept-Language")
        if let token = KeychainHelper.shared.read(key: .deviceToken) ?? AppSettings.shared.deviceToken, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        print("[EventsWS] Connecting via GatewayWebSocketTask to \(wsURL.absoluteString)")

        if Task.isCancelled || self.generation != gen {
            return false
        }

        return await withTaskCancellationHandler {
            await withCheckedContinuation { (continuation: CheckedContinuation<Bool, Never>) in
                var opened = false
                var finished = false
                let attemptAuthRejected = OSAllocatedUnfairLock(initialState: false)
                let attemptRateLimitDelay = OSAllocatedUnfairLock<TimeInterval>(initialState: 0)
                let continuationBox = OSAllocatedUnfairLock<CheckedContinuation<Bool, Never>?>(initialState: continuation)
                let resumeOnce: @Sendable (Bool) -> Void = { value in
                    let pending = continuationBox.withLock { slot -> CheckedContinuation<Bool, Never>? in
                        let current = slot
                        slot = nil
                        return current
                    }
                    pending?.resume(returning: value)
                }
                let previousCleanup = self.pendingContinuationCleanup.withLock { slot -> (@Sendable () -> Void)? in
                    let prev = slot
                    slot = { resumeOnce(false) }
                    return prev
                }
                previousCleanup?()

                let finish: @MainActor () -> Void = { [weak self] in
                    guard !finished else { return }
                    finished = true
                    let rejected = attemptAuthRejected.withLock { $0 }
                    let retryAfter = attemptRateLimitDelay.withLock { $0 }
                    if let self, self.generation == gen {
                        if rejected {
                            self.currentAuthRejected = true
                        }
                        if retryAfter > 0 {
                            self.currentRetryAfterDelay = max(self.currentRetryAfterDelay, retryAfter)
                            self.currentAttemptNotifiedRouteProbe = true
                        }
                        self.finishCurrent = nil
                        self.pendingContinuationCleanup.withLock { $0 = nil }
                        self.tearDown()
                        self.setConnected(false)
                    }
                    resumeOnce(opened)
                }
                self.finishCurrent = finish

                if Task.isCancelled || self.generation != gen {
                    finish()
                    return
                }

                let markOpened: @MainActor () -> Void = { [weak self] in
                    guard let self, self.generation == gen, !finished else { return }
                    if !opened {
                        print("[EventsWS] WebSocket handshake established")
                        opened = true
                        let openedNow = Date()
                        self.currentOpenedAt = openedNow
                        self.currentLastFrameAt = openedNow
                        self.hasEverConnected = true
                        self.connectionWatchdogTask?.cancel()
                        self.connectionWatchdogTask = nil
                        self.setConnected(true)
                        self.startKeepAlivePing(generation: gen, finish: finish)
                        self.startHeartbeatWatchdog(generation: gen, finish: finish)
                    }
                }

                let wsTask = GatewayWebSocketTask(
                    request: request,
                    requestTimeout: 20,
                    resourceTimeout: 86_400,
                    waitsForConnectivity: false,
                    onOpen: {
                        Task { @MainActor in
                            markOpened()
                        }
                    },
                    onClose: {
                        Task { @MainActor in
                            print("[EventsWS] WebSocket closed normally")
                            finish()
                        }
                    },
                    onFail: { error in
                        Task { @MainActor in
                            print("[EventsWS] WebSocket disconnected with error: \(error.localizedDescription)")
                            finish()
                        }
                    },
                    onAuthRejected: { [weak self] in
                        attemptAuthRejected.withLock { $0 = true }
                        Task { @MainActor [weak self] in
                            guard let self, self.generation == gen else { return }
                            self.currentAuthRejected = true
                        }
                    },
                    onRelayUnavailable: { [weak self] in
                        Task { @MainActor [weak self] in
                            guard let self, self.generation == gen else { return }
                            self.onNeedRouteProbe?()
                        }
                    },
                    onRateLimited: { [weak self] retryDelay in
                        attemptRateLimitDelay.withLock { $0 = max($0, retryDelay) }
                        Task { @MainActor [weak self] in
                            guard let self, self.generation == gen else { return }
                            self.currentRetryAfterDelay = max(self.currentRetryAfterDelay, retryDelay)
                            self.currentAttemptNotifiedRouteProbe = true
                        }
                    }
                )
                self.currentTask = wsTask
                wsTask.resume()
                self.receiveLoop(task: wsTask, generation: gen, finish: finish, onOpened: markOpened)

                connectionWatchdogTask = Task { [weak self] in
                    try? await Task.sleep(nanoseconds: 10_000_000_000)
                    guard let self, !Task.isCancelled, self.generation == gen, !opened else { return }
                    print("[EventsWS] Handshake watchdog timed out (10s), finishing attempt")
                    finish()
                }
            }
        } onCancel: {
            Task { @MainActor [weak self] in
                guard let self, self.generation == gen else { return }
                self.finishCurrent?()
            }
        }
    }

    /// Simulates an active `/gateway/events` heartbeat stream while running in Demo Mode so the
    /// home indicator dot and link diagnostics reflect live connected telemetry without network I/O.
    private func runDemoHeartbeat(generation gen: Int) async -> Bool {
        guard !Task.isCancelled, self.generation == gen else { return false }
        hasEverConnected = true
        supportsBeat = true
        desktopState = "ok"
        lastBeatAt = Date()
        lastServerTS = Int64(Date().timeIntervalSince1970 * 1000)
        beatCount &+= 1
        setConnected(true)
        onChange?()

        while !Task.isCancelled, self.generation == gen, DemoGateway.isEnabled {
            try? await Task.sleep(nanoseconds: 15_000_000_000)
            guard !Task.isCancelled, self.generation == gen, DemoGateway.isEnabled else { break }
            lastBeatAt = Date()
            lastServerTS = Int64(Date().timeIntervalSince1970 * 1000)
            desktopState = "ok"
            beatCount &+= 1
        }
        setConnected(false)
        return true
    }

    private func receiveLoop(
        task: GatewayWebSocketTask,
        generation gen: Int,
        finish: @escaping @MainActor () -> Void,
        onOpened: @escaping @MainActor () -> Void
    ) {
        task.receive { [weak self, weak task] result in
            Task { @MainActor [weak self, weak task] in
                guard let self, let task, self.generation == gen, self.currentTask === task else { return }
                switch result {
                case .success(let message):
                    onOpened()
                    let data: Data?
                    switch message {
                    case .string(let text):
                        data = text.data(using: .utf8)
                    case .data(let d):
                        data = d
                    }
                    if let data, !data.isEmpty, let frame = ConversationEventFrame.parse(data) {
                        self.noteFrame(frame)
                        if frame.type == "drafts_changed", let draftEvent = frame.draft {
                            let dRev = frame.draftsRev ?? (draftEvent.globalRev > 0 ? Int64(draftEvent.globalRev) : nil)
                            if let dRev, dRev > (self.lastDraftsRev ?? 0) {
                                self.lastDraftsRev = dRev
                            }
                            RoamingDraftSyncManager.shared.handleWSEvent(draftEvent)
                            self.onDraftChange?(draftEvent)
                        } else if frame.type == "summaries_delta", let delta = frame.summariesDelta {
                            self.onSummariesDelta?(delta)
                        } else if frame.type == "account_switched", let acc = frame.account {
                            if acc.epoch > 0 {
                                self.lastAccountEpoch = acc.epoch
                            }
                            self.onAccountSwitched?(acc)
                        } else if frame.type == "quota_changed", let acc = frame.account {
                            self.onQuotaChanged?(acc)
                        } else if frame.type == "alert", let alert = frame.alert {
                            self.onAlert?(alert)
                        } else if frame.type == "ui_preferences_changed" {
                            if let uRev = frame.uiPrefsRev, uRev > (self.lastUIPrefsRev ?? 0) {
                                self.lastUIPrefsRev = uRev
                            }
                            self.onUIPreferencesChange?()
                        } else if frame.type == "conversation_order_changed" {
                            if let oRev = frame.orderRev, oRev > (self.lastOrderRev ?? 0) {
                                self.lastOrderRev = oRev
                            }
                            self.onConversationOrderChange?()
                        } else if frame.type == "hello" {
                            if let oRev = frame.orderRev {
                                let prev = self.lastOrderRev
                                self.lastOrderRev = oRev
                                if let prev, oRev > prev {
                                    self.onConversationOrderChange?()
                                }
                            }
                            if let uRev = frame.uiPrefsRev {
                                let prev = self.lastUIPrefsRev
                                self.lastUIPrefsRev = uRev
                                if let prev, uRev > prev {
                                    self.onUIPreferencesChange?()
                                }
                            }
                            let draftsAdvanced: Bool = {
                                guard let dRev = frame.draftsRev else { return true }
                                let prev = self.lastDraftsRev
                                self.lastDraftsRev = dRev
                                guard let prev else { return true }
                                return dRev > prev
                            }()
                            if draftsAdvanced || !frame.unchanged {
                                RoamingDraftSyncManager.shared.pullDraftsOnConnect()
                            }
                            if let epoch = frame.accountEpoch, epoch > 0 {
                                let prev = self.lastAccountEpoch
                                self.lastAccountEpoch = epoch
                                if let prev, epoch != prev {
                                    self.onAccountSwitched?(AccountSwitchEvent(email: nil, epoch: epoch, reason: "hello_watermark"))
                                }
                            }
                        }
                        if frame.requestsRefresh {
                            self.onChange?()
                        }
                    }
                    self.receiveLoop(task: task, generation: gen, finish: finish, onOpened: onOpened)
                case .failure(let error):
                    print("[EventsWS] Receive error: \(error.localizedDescription)")
                    finish()
                }
            }
        }
    }

    private func startKeepAlivePing(
        generation gen: Int,
        finish: @escaping @MainActor () -> Void
    ) {
        pingTask?.cancel()
        pingTimeoutTask?.cancel()
        pingTimeoutTask = nil
        pingTask = Task { @MainActor [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 30_000_000_000) // 30s
                guard let self, !Task.isCancelled, self.generation == gen, let task = self.currentTask else { break }
                self.activePingSeq &+= 1
                let pingSeq = self.activePingSeq
                self.pingTimeoutTask?.cancel()
                self.pingTimeoutTask = Task { @MainActor [weak self, weak task] in
                    try? await Task.sleep(nanoseconds: UInt64(Self.pingTimeout * 1_000_000_000))
                    guard let self, let task, !Task.isCancelled,
                          self.generation == gen, self.currentTask === task,
                          self.completedPingSeq < pingSeq else { return }
                    print("[EventsWS] Keep-alive ping timed out (\(Int(Self.pingTimeout))s), forcing reconnect")
                    DiagnosticLogStore.shared.record(
                        tag: "EventsWS",
                        message: "Keep-alive ping timed out (\(Int(Self.pingTimeout))s), forcing reconnect",
                        level: "WARN"
                    )
                    self.currentAttemptNotifiedRouteProbe = true
                    self.onNeedRouteProbe?()
                    finish()
                }
                task.sendPing { [weak self, weak task] error in
                    Task { @MainActor [weak self, weak task] in
                        guard let self, let task,
                              self.generation == gen, self.currentTask === task else { return }
                        if self.completedPingSeq < pingSeq {
                            self.completedPingSeq = pingSeq
                        }
                        self.pingTimeoutTask?.cancel()
                        self.pingTimeoutTask = nil
                        if let error {
                            print("[EventsWS] Ping failure: \(error.localizedDescription), forcing reconnect")
                            DiagnosticLogStore.shared.record(
                                tag: "EventsWS",
                                message: "Keep-alive ping failed: \(error.localizedDescription)",
                                level: "WARN"
                            )
                            self.currentAttemptNotifiedRouteProbe = true
                            self.onNeedRouteProbe?()
                            finish()
                        }
                    }
                }
            }
        }
    }

    /// Active foreground watchdog that tears down half-open zombie sockets (e.g. Tailscale/VPN/NAT stalls
    /// where TCP stays superficially open and no frames arrive) before the link dot stays stuck indefinitely.
    private func startHeartbeatWatchdog(
        generation gen: Int,
        finish: @escaping @MainActor () -> Void
    ) {
        heartbeatWatchdogTask?.cancel()
        heartbeatWatchdogTask = Task { @MainActor [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: Self.watchdogCheckIntervalNs)
                guard let self, !Task.isCancelled, self.generation == gen, self.currentTask != nil else { break }
                guard let openedAt = self.currentOpenedAt else { continue }
                let now = Date()

                // Every gateway sends `hello` right after upgrade; if nothing arrives, tear down and retry.
                if !self.currentReceivedValidFrame {
                    let elapsed = now.timeIntervalSince(openedAt)
                    if elapsed >= Self.initialHelloTimeout {
                        print("[EventsWS] No initial hello frame after \(Int(elapsed))s, forcing reconnect")
                        DiagnosticLogStore.shared.record(
                            tag: "EventsWS",
                            message: "No initial hello frame after \(Int(elapsed))s, forcing reconnect",
                            level: "WARN"
                        )
                        self.currentAttemptNotifiedRouteProbe = true
                        self.onNeedRouteProbe?()
                        finish()
                        break
                    }
                    continue
                }

                // Modern gateways emit `beat` every 15s (`beatSec=15`); legacy gateways without `beat` rely on Ping/Pong above.
                guard self.supportsBeat else { continue }
                let refDate = max(openedAt, self.currentLastFrameAt ?? openedAt)
                let silence = now.timeIntervalSince(refDate)
                if silence >= Self.heartbeatSilenceTimeout {
                    if UIApplication.shared.applicationState == .active {
                        print("[EventsWS] Heartbeat silence watchdog triggered (\(Int(silence))s without frames), forcing reconnect")
                        DiagnosticLogStore.shared.record(
                            tag: "EventsWS",
                            message: "Heartbeat silence (\(Int(silence))s without frames), forcing reconnect",
                            level: "WARN"
                        )
                        self.currentAttemptNotifiedRouteProbe = true
                        self.onNeedRouteProbe?()
                    } else {
                        print("[EventsWS] Background wake detected stale socket (\(Int(silence))s without frames), reconnecting quietly")
                    }
                    finish()
                    break
                }
            }
        }
    }

    private func noteFrame(_ frame: ConversationEventFrame) {
        let now = Date()
        currentReceivedValidFrame = true
        currentLastFrameAt = now
        if frame.rev > 0 { lastRev = frame.rev }
        guard frame.isHeartbeat else { return }
        lastBeatAt = now
        beatCount &+= 1
        if let desktop = frame.desktop {
            supportsBeat = true
            desktopState = desktop
        }
        if let ts = frame.ts { lastServerTS = ts }
    }
}
