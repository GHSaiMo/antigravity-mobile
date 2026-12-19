import AVFoundation
import Foundation
import Observation
import os
#if canImport(UIKit)
import UIKit
#endif

/// Thread-safe audio transport gate shared between CoreAudio's realtime tap thread and MainActor.
/// Buffers early/reconnecting PCM chunks until the WebSocket handshake (and E2EE ws-open) succeeds
/// so dictation never drops first syllables or triggers POSIX ENOTCONN ("Socket is not connected").
private nonisolated final class DictationPCMGate: @unchecked Sendable {
    private static let maxPendingChunks = 64 // ~4s of 16kHz mono PCM16

    private struct State {
        var socket: GatewayWebSocketTask?
        var socketGen: UInt64 = 0
        var isOpen = false
        var pendingChunks: [Data] = []
        var lastMeterUptime: TimeInterval = 0
        var pendingMeterLevel: CGFloat = 0
    }

    private let lock = OSAllocatedUnfairLock(initialState: State())

    func prepareForNewSession() {
        lock.withLock { st in
            st.socket = nil
            st.socketGen = 0
            st.isOpen = false
            st.pendingChunks.removeAll(keepingCapacity: true)
            st.lastMeterUptime = 0
            st.pendingMeterLevel = 0
        }
    }

    /// Accumulates peak waveform levels across all CoreAudio tap buffers and emits the
    /// highest level since the previous tick once `minInterval` elapses, preventing short
    /// syllables from being skipped between display updates.
    func recordAndConsumeMeter(_ level: CGFloat, now: TimeInterval, minInterval: TimeInterval = 0.055) -> CGFloat? {
        lock.withLock { st in
            if level > st.pendingMeterLevel {
                st.pendingMeterLevel = level
            }
            guard now - st.lastMeterUptime >= minInterval else { return nil }
            st.lastMeterUptime = now
            let emitted = st.pendingMeterLevel
            st.pendingMeterLevel = 0
            return emitted
        }
    }

    func attachSocket(_ ws: GatewayWebSocketTask, socketGen: UInt64) {
        lock.withLock { st in
            st.socket = ws
            st.socketGen = socketGen
            st.isOpen = false
        }
    }

    func markOpenAndDrain(socketGen: UInt64) -> (GatewayWebSocketTask, [Data])? {
        lock.withLock { st in
            guard st.socketGen == socketGen, let ws = st.socket else { return nil }
            st.isOpen = true
            let chunks = st.pendingChunks
            st.pendingChunks.removeAll(keepingCapacity: true)
            return (ws, chunks)
        }
    }

    func markDisconnected(keepPending: Bool) {
        lock.withLock { st in
            st.socket = nil
            st.isOpen = false
            if !keepPending {
                st.pendingChunks.removeAll()
            }
        }
    }

    var isSocketOpen: Bool {
        lock.withLock { $0.isOpen && $0.socket != nil }
    }

    func enqueueOrSend(_ data: Data) {
        let target: GatewayWebSocketTask? = lock.withLock { st in
            if st.isOpen, let ws = st.socket {
                return ws
            }
            if st.pendingChunks.count >= Self.maxPendingChunks {
                st.pendingChunks.removeFirst()
            }
            st.pendingChunks.append(data)
            return nil
        }
        target?.send(.data(data)) { _ in }
    }
}

public enum DictationTriggerSource: Equatable {
    case none
    case voiceButton
    case inputBox
    case inlineMic
}

/// Dedicated serial background runtime for AVAudioSession and AVAudioEngine lifecycle.
/// Keeps CoreAudio hardware activation/teardown off MainActor so hold-to-talk UI transitions
/// and haptic feedback happen in 0ms without the 0.5-1.0s main-thread freeze.
private nonisolated final class DictationAudioRuntime: @unchecked Sendable {
    private struct LockState {
        var intendedGeneration: UInt64 = 0
        var hasEngine = false
    }

    private let queue = DispatchQueue(label: "com.multigravity.dictation.audio", qos: .userInteractive)
    private let stateLock = OSAllocatedUnfairLock(initialState: LockState())
    private var audioEngine: AVAudioEngine?
    private var isSessionActive = false

    var hasActiveEngine: Bool {
        stateLock.withLock { $0.hasEngine }
    }

    private func isIntended(_ generation: UInt64) -> Bool {
        stateLock.withLock { $0.intendedGeneration == generation }
    }

    func startCapture(
        generation: UInt64,
        gate: DictationPCMGate,
        micUnavailableError: String,
        onMeterLevel: @escaping @Sendable (CGFloat) -> Void,
        onFailure: @escaping @Sendable (String) -> Void
    ) {
        stateLock.withLock { st in
            st.intendedGeneration = generation
        }

        queue.async { [weak self] in
            guard let self else { return }
            guard self.isIntended(generation) else { return }

            let session = AVAudioSession.sharedInstance()
            if !self.isSessionActive || session.category != .playAndRecord || session.mode != .measurement {
                do {
                    try session.setCategory(.playAndRecord, mode: .measurement, options: [.defaultToSpeaker, .allowBluetoothHFP])
                    try session.setActive(true)
                    self.isSessionActive = true
                } catch {
                    if self.isIntended(generation) {
                        onFailure(String(localized: "无法配置音频会话: \(error.localizedDescription)"))
                    }
                    return
                }
            }

            guard self.isIntended(generation) else {
                self.deactivateSessionIfOwnedOnQueue()
                return
            }

            self.teardownEngineOnQueue()

            let engine = AVAudioEngine()
            let inputNode = engine.inputNode
            let hwFormat = inputNode.outputFormat(forBus: 0)
            guard hwFormat.sampleRate > 0, hwFormat.channelCount > 0 else {
                self.deactivateSessionIfOwnedOnQueue()
                if self.isIntended(generation) {
                    onFailure(micUnavailableError)
                }
                return
            }
            guard let targetFormat = AVAudioFormat(
                commonFormat: .pcmFormatInt16,
                sampleRate: 16000,
                channels: 1,
                interleaved: true
            ) else {
                self.deactivateSessionIfOwnedOnQueue()
                if self.isIntended(generation) {
                    onFailure(String(localized: "不支持 16kHz PCM 音频格式"))
                }
                return
            }
            guard let converter = AVAudioConverter(from: hwFormat, to: targetFormat) else {
                self.deactivateSessionIfOwnedOnQueue()
                if self.isIntended(generation) {
                    onFailure(String(localized: "音频采样率转换初始化失败"))
                }
                return
            }

            inputNode.installTap(onBus: 0, bufferSize: 2048, format: hwFormat) { buffer, _ in
                let ratio = targetFormat.sampleRate / max(1.0, hwFormat.sampleRate)
                let cap = AVAudioFrameCount(max(256, Int(Double(buffer.frameLength) * ratio) + 64))
                guard let outBuf = AVAudioPCMBuffer(pcmFormat: targetFormat, frameCapacity: cap) else { return }
                var err: NSError?
                var consumed = false
                let status = converter.convert(to: outBuf, error: &err) { _, outStatus in
                    if consumed {
                        outStatus.pointee = .noDataNow
                        return nil
                    }
                    consumed = true
                    outStatus.pointee = .haveData
                    return buffer
                }
                guard status != .error, err == nil, outBuf.frameLength > 0,
                      let ch = outBuf.int16ChannelData?[0] else { return }
                let frameCount = Int(outBuf.frameLength)
                let byteCount = frameCount * MemoryLayout<Int16>.size
                let data = Data(bytes: ch, count: byteCount)
                gate.enqueueOrSend(data)

                var sumSquares: Float = 0
                var peakAbs: Float = 0
                for i in 0..<frameCount {
                    let sample = Float(ch[i]) / 32768.0
                    let absSample = abs(sample)
                    if absSample > peakAbs {
                        peakAbs = absSample
                    }
                    sumSquares += sample * sample
                }
                let rms = sqrt(sumSquares / Float(max(1, frameCount)))
                let sampleLevel = AudioDictationManager.normalizedMeterLevel(rms: rms, peak: peakAbs)
                if let level = gate.recordAndConsumeMeter(sampleLevel, now: ProcessInfo.processInfo.systemUptime) {
                    onMeterLevel(level)
                }
            }

            guard self.isIntended(generation) else {
                inputNode.removeTap(onBus: 0)
                self.deactivateSessionIfOwnedOnQueue()
                return
            }

            do {
                try engine.start()
                self.audioEngine = engine
                self.stateLock.withLock { $0.hasEngine = true }
            } catch {
                inputNode.removeTap(onBus: 0)
                self.deactivateSessionIfOwnedOnQueue()
                if self.isIntended(generation) {
                    onFailure(String(localized: "启动麦克风失败: \(error.localizedDescription)"))
                }
            }
        }
    }

    func stopCapture(deactivateImmediately: Bool = true) {
        _ = deactivateImmediately
        stateLock.withLock { st in
            st.intendedGeneration = 0
            st.hasEngine = false
        }
        // Always release the owned playAndRecord session asynchronously off MainActor right after
        // teardown so background transitions, VoiceCallManager, AudioRecorderManager, and TTS are
        // never interrupted by a stale delayed deactivation timer.
        queue.async { [weak self] in
            guard let self else { return }
            self.teardownEngineOnQueue()
            self.deactivateSessionIfOwnedOnQueue()
        }
    }

    func stopForDeinit() {
        stateLock.withLock { st in
            st.intendedGeneration = 0
            st.hasEngine = false
        }
        let q = queue
        q.async { [audioEngine, isSessionActive] in
            if let engine = audioEngine {
                engine.inputNode.removeTap(onBus: 0)
                engine.stop()
            }
            if isSessionActive {
                let session = AVAudioSession.sharedInstance()
                if session.category == .playAndRecord && session.mode == .measurement {
                    try? session.setActive(false, options: .notifyOthersOnDeactivation)
                }
            }
        }
        self.audioEngine = nil
        self.isSessionActive = false
    }

    private func teardownEngineOnQueue() {
        if let engine = audioEngine {
            engine.inputNode.removeTap(onBus: 0)
            engine.stop()
            audioEngine = nil
        }
        stateLock.withLock { $0.hasEngine = false }
    }

    private func deactivateSessionIfOwnedOnQueue() {
        guard isSessionActive else { return }
        isSessionActive = false
        let session = AVAudioSession.sharedInstance()
        // Only deactivate if no other module (VoiceCall uses .voiceChat, TTS uses .playback) took over.
        if session.category == .playAndRecord && session.mode == .measurement {
            try? session.setActive(false, options: .notifyOthersOnDeactivation)
        }
    }
}

/// 原生流式语音听写管理器 (/gateway/audio/dictate)
@MainActor
@Observable
public final class AudioDictationManager {
    public private(set) var isDictating = false
    public private(set) var isFinalizing = false
    public private(set) var soundLevels: [CGFloat] = Array(repeating: idleSoundLevel, count: waveformBarCount)
    public var triggerSource: DictationTriggerSource = .none
    public var isHoldToTalkActive = false
    public var isCancellingHold = false

    private nonisolated static let waveformBarCount = 16
    private nonisolated static let idleSoundLevel: CGFloat = 0.0
    private static let maxReconnectAttempts = 2

    @ObservationIgnored private let audioRuntime = DictationAudioRuntime()
    @ObservationIgnored private nonisolated(unsafe) var webSocketTask: GatewayWebSocketTask?
    private let pcmGate = DictationPCMGate()
    private var isReceiving = false
    private var sessionGeneration: UInt64 = 0
    private var socketGeneration: UInt64 = 0
    private var activeCascadeId: String = ""
    private var activeBaseURL: URL?
    private var reconnectAttempts = 0
    @ObservationIgnored private nonisolated(unsafe) var reconnectTask: Task<Void, Never>?
    private var authRejectedInAttempt = false
    private var relayUnavailableInAttempt = false
    private var receivedServerError = false
    @ObservationIgnored private nonisolated(unsafe) var finalizeWaiters: [CheckedContinuation<String, Never>] = []
    private var onTranscriptUpdate: ((String) -> Void)?
    private var onError: ((String) -> Void)?
    @ObservationIgnored private nonisolated(unsafe) var backgroundObserver: NSObjectProtocol?

    // 句段多句累加状态机（防止停顿后新一句话冲掉前面已定稿的句子）
    private var initialRawText: String = ""
    private var committedText: String = ""
    private var currentInterim: String = ""
    public private(set) var didReceiveTranscriptInSession: Bool = false

    public var currentMergedText: String {
        Self.joinText(committedText, currentInterim)
    }

    public init() {
        #if canImport(UIKit)
        backgroundObserver = NotificationCenter.default.addObserver(
            forName: UIApplication.didEnterBackgroundNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                guard let self, self.isDictating || self.isFinalizing else { return }
                self.stop(deactivateAudioImmediately: true)
            }
        }
        #endif
    }

    deinit {
        if let observer = backgroundObserver {
            NotificationCenter.default.removeObserver(observer)
        }
        reconnectTask?.cancel()
        audioRuntime.stopForDeinit()
        webSocketTask?.cancel()
        for waiter in finalizeWaiters {
            waiter.resume(returning: "")
        }
        finalizeWaiters.removeAll()
    }

    public func start(
        cascadeId: String,
        baseURL: URL,
        initialText: String = "",
        triggerSource: DictationTriggerSource = .voiceButton,
        isHoldToTalk: Bool = false,
        onTranscriptUpdate: @escaping (String) -> Void,
        onError: @escaping (String) -> Void
    ) {
        if isDictating { return }
        if isReceiving || isFinalizing || webSocketTask != nil || reconnectTask != nil {
            cleanupWebSocket(expectedGeneration: sessionGeneration)
        }
        sessionGeneration &+= 1
        let activeGen = sessionGeneration

        self.initialRawText = initialText
        self.committedText = initialText.trimmingCharacters(in: .whitespacesAndNewlines)
        self.currentInterim = ""
        self.didReceiveTranscriptInSession = false
        self.activeCascadeId = cascadeId
        self.activeBaseURL = baseURL
        self.reconnectAttempts = 0
        self.authRejectedInAttempt = false
        self.relayUnavailableInAttempt = false
        self.receivedServerError = false

        self.onTranscriptUpdate = onTranscriptUpdate
        self.onError = onError

        pcmGate.prepareForNewSession()
        self.soundLevels = Array(repeating: Self.idleSoundLevel, count: Self.waveformBarCount)
        self.triggerSource = triggerSource
        self.isHoldToTalkActive = isHoldToTalk
        self.isCancellingHold = false
        self.isDictating = true
        self.isFinalizing = false
        self.isReceiving = true

        // Launch CoreAudio capture on the dedicated userInteractive serial queue immediately,
        // and defer WebSocket + Keychain/E2EE request setup to the next MainActor turn so the
        // touch-down visual & haptic frame commits with zero synchronous I/O.
        let micUnavailableMsg = Self.localizedMicUnavailableError()
        audioRuntime.startCapture(
            generation: activeGen,
            gate: pcmGate,
            micUnavailableError: micUnavailableMsg,
            onMeterLevel: { [weak self] level in
                Task { @MainActor [weak self] in
                    self?.pushSoundLevel(level, expectedGeneration: activeGen)
                }
            },
            onFailure: { [weak self] message in
                Task { @MainActor [weak self] in
                    guard let self, self.sessionGeneration == activeGen else { return }
                    self.onError?(message)
                    self.cleanupWebSocket(expectedGeneration: activeGen)
                }
            }
        )

        Task { @MainActor [weak self] in
            self?.openDictationWebSocket(sessionGen: activeGen)
        }
    }

    private func buildDictationRequest(cascadeId: String, baseURL: URL) -> URLRequest? {
        let cid = APIClient.encodeQueryValue(cascadeId)
        let mime = APIClient.encodeQueryValue("audio/pcm;rate=16000")
        return APIClient.shared.authorizedWebSocketRequest(
            pathAndQuery: "gateway/audio/dictate?cascadeId=\(cid)&mimeType=\(mime)&supportsReplace=1",
            baseURL: baseURL
        )
    }

    private func openDictationWebSocket(sessionGen: UInt64) {
        guard isDictating, sessionGen == sessionGeneration, let baseURL = activeBaseURL else { return }
        guard let request = buildDictationRequest(cascadeId: activeCascadeId, baseURL: baseURL) else {
            onError?(String(localized: "无法构建语音识别连接"))
            cleanupWebSocket(expectedGeneration: sessionGen)
            return
        }

        socketGeneration &+= 1
        let sockGen = socketGeneration
        authRejectedInAttempt = false
        relayUnavailableInAttempt = false

        let ws = GatewayWebSocketTask(
            request: request,
            requestTimeout: 15,
            resourceTimeout: 600,
            onOpen: { [weak self] in
                Task { @MainActor [weak self] in
                    self?.handleSocketOpened(sessionGen: sessionGen, socketGen: sockGen)
                }
            },
            onClose: { [weak self] in
                Task { @MainActor [weak self] in
                    self?.handleSocketTransportFailure(
                        URLError(.networkConnectionLost),
                        sessionGen: sessionGen,
                        socketGen: sockGen
                    )
                }
            },
            onFail: { [weak self] error in
                Task { @MainActor [weak self] in
                    self?.handleSocketTransportFailure(
                        error,
                        sessionGen: sessionGen,
                        socketGen: sockGen
                    )
                }
            },
            onAuthRejected: { [weak self] in
                Task { @MainActor [weak self] in
                    guard let self, self.sessionGeneration == sessionGen, self.socketGeneration == sockGen else { return }
                    self.authRejectedInAttempt = true
                }
            },
            onRelayUnavailable: { [weak self] in
                Task { @MainActor [weak self] in
                    guard let self, self.sessionGeneration == sessionGen, self.socketGeneration == sockGen else { return }
                    self.relayUnavailableInAttempt = true
                }
            }
        )

        self.webSocketTask = ws
        pcmGate.attachSocket(ws, socketGen: sockGen)
        ws.resume()
        receiveNextMessage(sessionGen: sessionGen, socketGen: sockGen)
    }

    private func handleSocketOpened(sessionGen: UInt64, socketGen: UInt64) {
        guard sessionGen == sessionGeneration, socketGen == socketGeneration else { return }
        reconnectAttempts = 0
        guard let (ws, bufferedChunks) = pcmGate.markOpenAndDrain(socketGen: socketGen) else { return }
        for chunk in bufferedChunks {
            ws.send(.data(chunk)) { _ in }
        }
        // If the user already tapped stop before the socket finished opening, flush buffered PCM
        // and send the end signal now so short dictations still finalize cleanly.
        if isFinalizing && !isDictating {
            ws.send(.string("{\"type\":\"end\"}")) { _ in }
        }
    }

    private func handleSocketTransportFailure(_ error: any Error, sessionGen: UInt64, socketGen: UInt64) {
        guard isReceiving, sessionGen == sessionGeneration, socketGen == socketGeneration else { return }

        // If we are already finalizing after user stopped speaking, close cleanly without alarming error.
        if !isDictating || isFinalizing {
            cleanupWebSocket(expectedGeneration: sessionGen)
            return
        }

        // Invalidate this socket generation so duplicate callbacks (receive failure + onFail/onClose)
        // never trigger multiple reconnect timers or duplicate error toasts.
        socketGeneration &+= 1
        webSocketTask?.cancel()
        webSocketTask = nil

        if !receivedServerError && !authRejectedInAttempt && reconnectAttempts < Self.maxReconnectAttempts {
            reconnectAttempts += 1
            if !currentInterim.isEmpty {
                committedText = Self.joinText(committedText, currentInterim)
                currentInterim = ""
                onTranscriptUpdate?(committedText)
            }
            pcmGate.markDisconnected(keepPending: true)
            let delayNs: UInt64 = reconnectAttempts == 1 ? 300_000_000 : 800_000_000
            reconnectTask?.cancel()
            reconnectTask = Task { @MainActor [weak self] in
                try? await Task.sleep(nanoseconds: delayNs)
                guard let self, !Task.isCancelled, self.isDictating, self.sessionGeneration == sessionGen else { return }
                self.openDictationWebSocket(sessionGen: sessionGen)
            }
            return
        }

        let friendly = Self.userFriendlyErrorMessage(
            error: error,
            authRejected: authRejectedInAttempt,
            relayUnavailable: relayUnavailableInAttempt
        )
        onError?(friendly)
        cleanupWebSocket(expectedGeneration: sessionGen)
    }

    /// 取消本次听写并丢弃本次识别文本，将输入框回滚至听写前的原始草稿。
    public func cancel() {
        let restoreText = initialRawText
        let callback = onTranscriptUpdate
        sessionGeneration &+= 1
        socketGeneration &+= 1
        reconnectTask?.cancel()
        reconnectTask = nil
        stopAudioCapture()
        isReceiving = false
        isFinalizing = false
        triggerSource = .none
        isHoldToTalkActive = false
        isCancellingHold = false
        pcmGate.markDisconnected(keepPending: false)
        webSocketTask?.cancel()
        webSocketTask = nil
        committedText = restoreText.trimmingCharacters(in: .whitespacesAndNewlines)
        currentInterim = ""
        callback?(restoreText)
        if !finalizeWaiters.isEmpty {
            let waiters = finalizeWaiters
            finalizeWaiters.removeAll()
            for waiter in waiters {
                waiter.resume(returning: restoreText)
            }
        }
    }

    public func stop(deactivateAudioImmediately: Bool = false) {
        guard isDictating || isReceiving || audioRuntime.hasActiveEngine || webSocketTask != nil || reconnectTask != nil else { return }
        let gen = sessionGeneration
        reconnectTask?.cancel()
        reconnectTask = nil
        stopAudioCapture(deactivateImmediately: deactivateAudioImmediately)

        if let ws = webSocketTask, isReceiving {
            isFinalizing = true
            if pcmGate.isSocketOpen {
                ws.send(.string("{\"type\":\"end\"}")) { [weak self] _ in
                    // 保留接收窗口（绑定代际号），等待上游或自定义 OpenAI 兼容 STT 返回最终识别结果及 complete 标志
                    DispatchQueue.main.asyncAfter(deadline: .now() + 12.0) { [weak self] in
                        self?.cleanupWebSocket(expectedGeneration: gen)
                    }
                }
            } else {
                // Socket still handshaking: give it a window to open, flush buffered speech and end.
                DispatchQueue.main.asyncAfter(deadline: .now() + 12.0) { [weak self] in
                    self?.cleanupWebSocket(expectedGeneration: gen)
                }
            }
        } else {
            cleanupWebSocket(expectedGeneration: gen)
        }
    }

    /// 停止听写并等待最终识别片段定稿后再返回，防止点击发送时丢失末尾 1-2 个词或事后倒灌输入框。
    public func stopAndFlush(timeoutSeconds: Double = 12.0) async -> String {
        if !isDictating && !isReceiving && !isFinalizing && !audioRuntime.hasActiveEngine && webSocketTask == nil && reconnectTask == nil {
            return currentMergedText
        }
        let gen = sessionGeneration
        if isDictating || audioRuntime.hasActiveEngine {
            stop()
        }
        if !isReceiving && !isFinalizing {
            return currentMergedText
        }
        if Task.isCancelled {
            cleanupWebSocket(expectedGeneration: gen)
            return currentMergedText
        }
        return await withTaskCancellationHandler {
            await withCheckedContinuation { continuation in
                if Task.isCancelled || (!isReceiving && !isFinalizing) {
                    cleanupWebSocket(expectedGeneration: gen)
                    continuation.resume(returning: currentMergedText)
                    return
                }
                finalizeWaiters.append(continuation)
                DispatchQueue.main.asyncAfter(deadline: .now() + timeoutSeconds) { [weak self] in
                    self?.cleanupWebSocket(expectedGeneration: gen)
                }
            }
        } onCancel: {
            Task { @MainActor [weak self] in
                self?.cleanupWebSocket(expectedGeneration: gen)
            }
        }
    }

    /// Converts raw Int16 PCM RMS + peak into a perceptual 0...1 waveform level via dBFS,
    /// keeping quiet ambient noise calm at zero while giving normal `.measurement` speech
    /// clear, dynamic vertical movement without modifying the PCM audio sent upstream.
    fileprivate nonisolated static func normalizedMeterLevel(rms: Float, peak: Float) -> CGFloat {
        let energy = max(rms, peak * 0.45)
        guard energy > 1e-6 else { return 0 }
        let db = 20.0 * log10(Double(energy))
        let minDb = -52.0
        let maxDb = -14.0
        let clamped = max(minDb, min(maxDb, db))
        let normalized = (clamped - minDb) / (maxDb - minDb)
        let shaped = pow(normalized, 1.15)
        return CGFloat(min(1.0, max(0.0, shaped)))
    }

    private func pushSoundLevel(_ level: CGFloat, expectedGeneration: UInt64) {
        guard isDictating, expectedGeneration == sessionGeneration else { return }
        var next = soundLevels
        if !next.isEmpty {
            next.removeFirst()
        }
        next.append(level)
        soundLevels = next
    }

    private func stopAudioCapture(deactivateImmediately: Bool = false) {
        isDictating = false
        isHoldToTalkActive = false
        isCancellingHold = false
        soundLevels = Array(repeating: Self.idleSoundLevel, count: Self.waveformBarCount)
        audioRuntime.stopCapture(deactivateImmediately: deactivateImmediately)
    }

    private func cleanupWebSocket(expectedGeneration: UInt64? = nil) {
        if let expected = expectedGeneration, expected != sessionGeneration {
            return
        }
        reconnectTask?.cancel()
        reconnectTask = nil
        if isDictating || audioRuntime.hasActiveEngine {
            stopAudioCapture()
        }
        let hadActive = isReceiving || isFinalizing || webSocketTask != nil
        isReceiving = false
        isFinalizing = false
        triggerSource = .none
        isHoldToTalkActive = false
        isCancellingHold = false
        socketGeneration &+= 1
        pcmGate.markDisconnected(keepPending: false)
        webSocketTask?.cancel()
        webSocketTask = nil

        // 若连接关闭时仍有尚未定稿的临时文本，自动提交定稿
        if hadActive && !currentInterim.isEmpty {
            committedText = Self.joinText(committedText, currentInterim)
            currentInterim = ""
            onTranscriptUpdate?(committedText)
        }
        if !finalizeWaiters.isEmpty {
            let waiters = finalizeWaiters
            finalizeWaiters.removeAll()
            let finalOutput = committedText
            for waiter in waiters {
                waiter.resume(returning: finalOutput)
            }
        }
    }

    private func receiveNextMessage(sessionGen: UInt64, socketGen: UInt64) {
        guard isReceiving, sessionGen == sessionGeneration, socketGen == socketGeneration, let ws = webSocketTask else { return }
        ws.receive { [weak self] result in
            Task { @MainActor [weak self] in
                guard let s = self, s.isReceiving, sessionGen == s.sessionGeneration, socketGen == s.socketGeneration else { return }
                switch result {
                case .success(let message):
                    if case .string(let text) = message {
                        s.handleServerJSON(text, generation: sessionGen)
                    } else if case .data(let data) = message, let text = String(data: data, encoding: .utf8) {
                        s.handleServerJSON(text, generation: sessionGen)
                    }
                    s.receiveNextMessage(sessionGen: sessionGen, socketGen: socketGen)
                case .failure(let error):
                    s.handleSocketTransportFailure(error, sessionGen: sessionGen, socketGen: socketGen)
                }
            }
        }
    }

    private func handleServerJSON(_ raw: String, generation gen: UInt64) {
        guard gen == sessionGeneration,
              let data = raw.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return }
        if let err = obj["error"] as? String, !err.isEmpty {
            let errCode = (obj["code"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines)
            if let errCode, !errCode.isEmpty {
                ErrorDiagnostics.recordStructuredContext(
                    StructuredErrorContext(
                        mgyError: errCode,
                        rawDetail: err
                    ),
                    forDescription: err
                )
            }
            receivedServerError = true
            onError?(err)
            cleanupWebSocket(expectedGeneration: gen)
            return
        }
        if let type = obj["type"] as? String, type == "complete" {
            cleanupWebSocket(expectedGeneration: gen)
            return
        }
        let direct = (obj["text"] as? String) ?? (obj["transcript"] as? String) ?? ""
        let transcriptionNested = ((obj["transcription"] as? [String: Any])?["text"] as? String) ?? ""
        let updateNested = ((obj["update"] as? [String: Any])?["text"] as? String) ?? ""
        let resolved = !direct.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? direct
            : (!transcriptionNested.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? transcriptionNested : updateNested)

        let isFinalDirect = obj["isFinal"] as? Bool
        let isFinalNested = (obj["transcription"] as? [String: Any])?["isFinal"] as? Bool
        let isFinal = isFinalDirect ?? isFinalNested ?? false
        let isReplaceDirect = obj["replace"] as? Bool
        let isReplaceNested = (obj["transcription"] as? [String: Any])?["replace"] as? Bool
        let isReplace = isReplaceDirect ?? isReplaceNested ?? false

        if !resolved.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            didReceiveTranscriptInSession = true
            if isReplace {
                // 整段口语精修定稿：保留听写前已有草稿，整体替换本次听写内容（防止重复拼接）
                let basePrefix = initialRawText.trimmingCharacters(in: .whitespacesAndNewlines)
                committedText = Self.joinText(basePrefix, resolved)
                currentInterim = ""
                onTranscriptUpdate?(committedText)
            } else if isFinal {
                // 当前句子已定稿：提交进 committedText，并清空临时区
                committedText = Self.joinText(committedText, resolved)
                currentInterim = ""
                onTranscriptUpdate?(committedText)
            } else {
                // 当前句子正在流式识别中：拼在已定稿文本后面实时预览
                currentInterim = resolved
                let merged = Self.joinText(committedText, currentInterim)
                onTranscriptUpdate?(merged)
            }
        }
    }

    private static func localizedMicUnavailableError() -> String {
        switch AppUILanguage.current {
        case .zhHans: return "麦克风暂不可用，请在系统设置中检查麦克风权限后重试"
        case .zhHant: return "麥克風暫時無法使用，請在系統設定中檢查麥克風權限後重試"
        case .ja: return "マイクを利用できません。システム設定でマイク権限を確認して再試行してください"
        case .tr: return "Mikrofon kullanılamıyor. Sistem ayarlarından mikrofon iznini kontrol edip tekrar deneyin"
        case .vi: return "Không thể truy cập micro. Hãy kiểm tra quyền micro trong Cài đặt hệ thống rồi thử lại"
        case .ko: return "마이크를 사용할 수 없습니다. 시스템 설정에서 마이크 권한을 확인한 뒤 다시 시도해 주세요"
        case .ptBR: return "Microfone indisponível. Verifique a permissão de microfone nos Ajustes e tente novamente"
        case .ru: return "Микрофон недоступен. Проверьте доступ к микрофону в настройках и повторите попытку"
        case .es: return "Micrófono no disponible. Comprueba el permiso de micrófono en Ajustes y vuelve a intentarlo"
        case .de: return "Mikrofon nicht verfügbar. Prüfe die Mikrofonberechtigung in den Einstellungen und versuche es erneut"
        case .fr: return "Microphone indisponible. Vérifiez l'autorisation du microphone dans les Réglages puis réessayez"
        case .id: return "Mikrofon tidak tersedia. Periksa izin mikrofon di Pengaturan lalu coba lagi"
        case .th: return "ไม่สามารถใช้งานไมโครโฟนได้ กรุณาตรวจสอบสิทธิ์ไมโครโฟนในการตั้งค่าแล้วลองอีกครั้ง"
        case .it: return "Microfono non disponibile. Controlla il permesso del microfono nelle Impostazioni e riprova"
        case .pl: return "Mikrofon jest niedostępny. Sprawdź uprawnienia mikrofonu w Ustawieniach i spróbuj ponownie"
        case .ar: return "الميكروفون غير متاح. تحقق من إذن الميكروفون في الإعدادات ثم حاول مجددًا"
        case .uk: return "Мікрофон недоступний. Перевірте дозвіл мікрофона в Налаштуваннях і спробуйте ще раз"
        case .he: return "המיקרופון אינו זמין. בדוק את הרשאת המיקרופון בהגדרות ונסה שוב"
        case .ms: return "Mikrofon tidak tersedia. Semak kebenaran mikrofon dalam Tetapan dan cuba lagi"
        case .en: return "Microphone unavailable. Check microphone permission in Settings and try again."
        }
    }

    private static func userFriendlyErrorMessage(
        error: any Error,
        authRejected: Bool,
        relayUnavailable: Bool
    ) -> String {
        if authRejected {
            switch AppUILanguage.current {
            case .zhHans: return "设备认证已失效，请重新配对后再使用语音听写"
            case .zhHant: return "裝置認證已失效，請重新配對後再使用語音聽寫"
            case .ja: return "デバイス認証が無効です。再ペアリングしてから音声入力をお試しください"
            case .tr: return "Cihaz kimlik doğrulaması geçersiz. Sesli dikteyi kullanmak için yeniden eşleştirin"
            case .vi: return "Xác thực thiết bị đã hết hạn. Hãy ghép nối lại trước khi dùng nhập liệu giọng nói"
            case .ko: return "기기 인증이 만료되었습니다. 다시 페어링한 뒤 음성 받아쓰기를 사용해 주세요"
            case .ptBR: return "Autenticação do dispositivo expirada. Emparelhe novamente antes de usar o ditado"
            case .ru: return "Авторизация устройства недействительна. Выполните повторное сопряжение для диктовки"
            case .es: return "La autenticación del dispositivo caducó. Vuelve a emparejarlo antes de usar el dictado"
            case .de: return "Geräteauthentifizierung abgelaufen. Bitte erneut koppeln, um das Diktieren zu nutzen"
            case .fr: return "L'authentification de l'appareil a expiré. Veuillez réassocier l'appareil pour la dictée"
            case .id: return "Autentikasi perangkat kedaluwarsa. Pasangkan ulang sebelum menggunakan dikte suara"
            case .th: return "การยืนยันตัวตนอุปกรณ์หมดอายุ กรุณาจับคู่ใหม่ก่อนใช้การพิมพ์ด้วยเสียง"
            case .it: return "Autenticazione del dispositivo scaduta. Ripeti l'abbinamento prima di usare la dettatura vocale"
            case .pl: return "Uwierzytelnienie urządzenia wygasło. Sparuj ponownie przed użyciem dyktowania głosowego"
            case .ar: return "انتهت صلاحية مصادقة الجهاز. يرجى إعادة الاقتران قبل استخدام الإملاء الصوتي"
            case .uk: return "Термін автентифікації пристрою минув. Виконайте повторне парування перед голосовим введенням"
            case .he: return "אימות המכשיר פג תוקף. בצע צימוד מחדש לפני השימוש בהכתבה קולית"
            case .ms: return "Pengesahan peranti telah tamat tempoh. Sila padankan semula sebelum menggunakan imlak suara"
            case .en: return "Device authentication expired. Please re-pair before using voice dictation."
            }
        }
        if relayUnavailable {
            switch AppUILanguage.current {
            case .zhHans: return "电脑端网关或 Antigravity 暂不可用，请确认电脑端在线后重试"
            case .zhHant: return "電腦端閘道或 Antigravity 暫時無法使用，請確認電腦端在線後重試"
            case .ja: return "PC 側のゲートウェイまたは Antigravity が利用できません。オンライン状態を確認して再試行してください"
            case .tr: return "Bilgisayardaki ağ geçidi veya Antigravity şu anda kullanılamıyor. Çevrimiçi olduğunu doğrulayıp tekrar deneyin"
            case .vi: return "Gateway hoặc Antigravity trên máy tính tạm thời không khả dụng. Hãy kiểm tra kết nối rồi thử lại"
            case .ko: return "컴퓨터의 게이트웨이 또는 Antigravity에 연결할 수 없습니다. 온라인 상태를 확인 후 다시 시도해 주세요"
            case .ptBR: return "O gateway ou o Antigravity no computador está indisponível. Verifique se está online e tente novamente"
            case .ru: return "Шлюз или Antigravity на компьютере недоступны. Убедитесь, что компьютер в сети, и повторите"
            case .es: return "El gateway o Antigravity en tu equipo no está disponible. Comprueba que esté en línea y reintenta"
            case .de: return "Gateway oder Antigravity auf dem Computer ist nicht erreichbar. Prüfe die Verbindung und versuche es erneut"
            case .fr: return "La passerelle ou Antigravity sur votre ordinateur est indisponible. Vérifiez la connexion et réessayez"
            case .id: return "Gateway atau Antigravity di komputer sedang tidak tersedia. Pastikan komputer online lalu coba lagi"
            case .th: return "เกตเวย์หรือ Antigravity บนคอมพิวเตอร์ไม่พร้อมใช้งาน กรุณาตรวจสอบว่าออนไลน์แล้วลองใหม่"
            case .it: return "Gateway o Antigravity sul computer non disponibile. Verifica che sia online e riprova"
            case .pl: return "Gateway lub Antigravity na komputerze jest niedostępny. Upewnij się, że jest online i spróbuj ponownie"
            case .ar: return "البوابة أو Antigravity على جهاز الكمبيوتر غير متاح حاليًا. تأكد من اتصاله ثم حاول مجددًا"
            case .uk: return "Шлюз або Antigravity на комп’ютері недоступні. Переконайтеся, що вони в мережі, та спробуйте ще раз"
            case .he: return "ה-Gateway או Antigravity במחשב אינם זמינים כרגע. ודא שהם מקוונים ונסה שוב"
            case .ms: return "Gateway atau Antigravity pada komputer tidak tersedia sekarang. Pastikan ia dalam talian dan cuba lagi"
            case .en: return "Gateway or Antigravity on your computer is currently unavailable. Confirm it is online and try again."
            }
        }

        let nsErr = error as NSError
        let isTransientSocketError: Bool = {
            if nsErr.domain == NSPOSIXErrorDomain {
                // ENOTCONN (57 "Socket is not connected"), ECONNRESET (54), EPIPE (32), ETIMEDOUT (60), ECONNABORTED (53)
                return [57, 54, 32, 60, 53].contains(nsErr.code)
            }
            if nsErr.domain == NSURLErrorDomain {
                let code = URLError.Code(rawValue: nsErr.code)
                return code == .networkConnectionLost ||
                    code == .notConnectedToInternet ||
                    code == .timedOut ||
                    code == .cannotConnectToHost ||
                    code == .cannotFindHost
            }
            let lower = nsErr.localizedDescription.lowercased()
            return lower.contains("socket is not connected") || lower.contains("socket未连接")
        }()

        if isTransientSocketError {
            switch AppUILanguage.current {
            case .zhHans: return "语音听写连接已中断（重连未成功），请确认网络畅通且电脑端 Antigravity 运行正常后重试"
            case .zhHant: return "語音聽寫連線已中斷（重連未成功），請確認網路暢通且電腦端 Antigravity 運行正常後重試"
            case .ja: return "音声入力の接続が切断されました。ネットワークと PC 側の Antigravity の稼働状況を確認して再試行してください"
            case .tr: return "Sesli dikte bağlantısı kesildi. Ağ bağlantısını ve bilgisayardaki Antigravity durumunu kontrol edip tekrar deneyin"
            case .vi: return "Kết nối nhập liệu giọng nói bị gián đoạn. Hãy kiểm tra mạng và Antigravity trên máy tính rồi thử lại"
            case .ko: return "음성 받아쓰기 연결이 끊어졌습니다. 네트워크와 컴퓨터의 Antigravity 실행 상태를 확인한 뒤 다시 시도해 주세요"
            case .ptBR: return "A conexão do ditado foi interrompida. Verifique a rede e se o Antigravity está ativo no computador e tente novamente"
            case .ru: return "Соединение диктовки прервано. Проверьте сеть и работу Antigravity на компьютере, затем повторите"
            case .es: return "Se interrumpió la conexión del dictado. Comprueba la red y que Antigravity esté activo en tu equipo y reintenta"
            case .de: return "Diktierverbindung unterbrochen. Prüfe Netzwerk und Antigravity auf dem Computer und versuche es erneut"
            case .fr: return "La connexion de dictée a été interrompue. Vérifiez le réseau et qu'Antigravity fonctionne sur votre ordinateur, puis réessayez"
            case .id: return "Koneksi dikte suara terputus. Periksa jaringan dan pastikan Antigravity aktif di komputer lalu coba lagi"
            case .th: return "การเชื่อมต่อพิมพ์ด้วยเสียงขาดหาย กรุณาตรวจสอบเครือข่ายและ Antigravity บนคอมพิวเตอร์แล้วลองใหม่"
            case .it: return "Connessione di dettatura vocale interrotta. Controlla la rete e verifica che Antigravity sia attivo sul computer, poi riprova"
            case .pl: return "Połączenie dyktowania głosowego zostało przerwane. Sprawdź sieć oraz czy Antigravity działa na komputerze, a następnie spróbuj ponownie"
            case .ar: return "انقطع اتصال الإملاء الصوتي بعد إعادة المحاولة. تحقق من الشبكة وتأكد من تشغيل Antigravity على جهاز الكمبيوتر ثم حاول مجددًا"
            case .uk: return "З’єднання голосового введення перервано. Перевірте мережу та роботу Antigravity на комп’ютері й спробуйте ще раз"
            case .he: return "חיבור ההכתבה הקולית נותק לאחר ניסיון חוזר. בדוק את הרשת וודא ש-Antigravity פועל במחשב"
            case .ms: return "Sambungan imlak suara terputus selepas cuba semula. Semak rangkaian anda dan pastikan Antigravity sedang berjalan di komputer"
            case .en: return "Voice dictation connection dropped after retrying. Check your network and ensure Antigravity is running on your computer."
            }
        }
        return String(localized: "语音识别连接中断: \(error.localizedDescription)")
    }

    private static func joinText(_ base: String, _ append: String) -> String {
        let b = base.trimmingCharacters(in: .whitespacesAndNewlines)
        let a = append.trimmingCharacters(in: .whitespacesAndNewlines)
        if b.isEmpty { return a }
        if a.isEmpty { return b }
        if base.hasSuffix(" ") || base.hasSuffix("\n") || append.hasPrefix(" ") {
            return base + append
        }
        guard let lastB = b.last, let firstA = a.first else { return "\(b) \(a)" }
        if isCJK(lastB) || isCJK(firstA) {
            return "\(b)\(a)"
        }
        return "\(b) \(a)"
    }

    private static func isCJK(_ c: Character) -> Bool {
        guard let scalar = c.unicodeScalars.first else { return false }
        let v = scalar.value
        return (v >= 0x4E00 && v <= 0x9FFF) ||
               (v >= 0x3400 && v <= 0x4DBF) ||
               (v >= 0x3000 && v <= 0x303F) ||
               (v >= 0x3040 && v <= 0x309F) || // Hiragana
               (v >= 0x30A0 && v <= 0x30FF) || // Katakana
               (v >= 0xFF00 && v <= 0xFFEF)
    }
}

/// 消息旁白语音播报播放器 (/gateway/narration + 系统 AVSpeechSynthesizer 兜底)
@MainActor
@Observable
public final class NarrationAudioPlayer: NSObject, AVAudioPlayerDelegate, AVSpeechSynthesizerDelegate {
    public private(set) var isPlaying = false
    public private(set) var statusLabel = ""

    private var audioPlayer: AVAudioPlayer?
    private var synthesizer: AVSpeechSynthesizer?
    private var playTask: Task<Void, Never>?
    private var preserveVoiceSession: Bool = false
    private var onFinishedCallback: (() -> Void)?

    public override init() {
        super.init()
    }

    public func play(
        text: String,
        baseURL: URL?,
        duckOthers: Bool = false,
        preserveVoiceSession: Bool = false,
        onFinished: (() -> Void)? = nil
    ) {
        let cleaned = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleaned.isEmpty else {
            onFinished?()
            return
        }
        stop()
        self.preserveVoiceSession = preserveVoiceSession
        self.onFinishedCallback = onFinished
        isPlaying = true
        statusLabel = String(localized: "正在合成语音…")

        playTask = Task { @MainActor [weak self] in
            guard let self else { return }
            if let baseURL,
               let audioData = try? await APIClient.shared.synthesizeNarrationAudio(text: cleaned, baseURL: baseURL),
               !Task.isCancelled {
                do {
                    if !preserveVoiceSession {
                        let opts: AVAudioSession.CategoryOptions = duckOthers ? [.duckOthers] : []
                        try AVAudioSession.sharedInstance().setCategory(.playback, mode: .spokenAudio, options: opts)
                        try AVAudioSession.sharedInstance().setActive(true)
                    }
                    let player = try AVAudioPlayer(data: audioData)
                    player.delegate = self
                    self.audioPlayer = player
                    self.statusLabel = String(localized: "语音播报中")
                    player.play()
                    return
                } catch {
                    // fallback to system TTS
                }
            }
            if !Task.isCancelled {
                self.speakWithSystemTTS(cleaned, duckOthers: duckOthers, preserveVoiceSession: preserveVoiceSession)
            }
        }
    }

    public func stop() {
        let wasActive = isPlaying || audioPlayer != nil || synthesizer != nil
        let shouldDeactivate = wasActive && !preserveVoiceSession
        let callback = onFinishedCallback
        onFinishedCallback = nil
        preserveVoiceSession = false
        playTask?.cancel()
        playTask = nil
        audioPlayer?.stop()
        audioPlayer = nil
        synthesizer?.stopSpeaking(at: .immediate)
        synthesizer = nil
        isPlaying = false
        statusLabel = ""
        if shouldDeactivate {
            try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        }
        callback?()
    }

    private static func preferredTTSLanguageCode() -> String {
        switch AppUILanguage.current {
        case .zhHant:
            let raw = (Locale.preferredLanguages.first ?? "").replacingOccurrences(of: "_", with: "-").lowercased()
            if raw.contains("-hk") || raw.contains("-mo") {
                return "zh-HK"
            }
            return "zh-TW"
        case .zhHans:
            return "zh-CN"
        case .ja:
            return "ja-JP"
        case .tr:
            return "tr-TR"
        case .vi:
            return "vi-VN"
        case .ko:
            return "ko-KR"
        case .ptBR:
            return "pt-BR"
        case .ru:
            return "ru-RU"
        case .es:
            return "es-ES"
        case .de:
            return "de-DE"
        case .fr:
            return "fr-FR"
        case .id:
            return "id-ID"
        case .th:
            return "th-TH"
        case .it:
            return "it-IT"
        case .pl:
            return "pl-PL"
        case .ar:
            return "ar-SA"
        case .uk:
            return "uk-UA"
        case .he:
            return "he-IL"
        case .ms:
            return "ms-MY"
        case .en:
            return "en-US"
        }
    }

    private func speakWithSystemTTS(_ text: String, duckOthers: Bool = false, preserveVoiceSession: Bool = false) {
        statusLabel = String(localized: "系统朗读中")
        if !preserveVoiceSession {
            let opts: AVAudioSession.CategoryOptions = duckOthers ? [.duckOthers] : []
            try? AVAudioSession.sharedInstance().setCategory(.playback, mode: .spokenAudio, options: opts)
            try? AVAudioSession.sharedInstance().setActive(true)
        }
        let synth = AVSpeechSynthesizer()
        synth.delegate = self
        let utterance = AVSpeechUtterance(string: text)
        utterance.voice = AVSpeechSynthesisVoice(language: Self.preferredTTSLanguageCode())
        utterance.rate = AVSpeechUtteranceDefaultSpeechRate
        self.synthesizer = synth
        synth.speak(utterance)
    }

    nonisolated public func audioPlayerDidFinishPlaying(_ player: AVAudioPlayer, successfully flag: Bool) {
        let finishedId = ObjectIdentifier(player)
        Task { @MainActor [weak self] in
            guard let self, self.audioPlayer.map(ObjectIdentifier.init) == finishedId else { return }
            self.stop()
        }
    }

    nonisolated public func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didFinish utterance: AVSpeechUtterance) {
        let finishedId = ObjectIdentifier(synthesizer)
        Task { @MainActor [weak self] in
            guard let self, self.synthesizer.map(ObjectIdentifier.init) == finishedId else { return }
            self.stop()
        }
    }
}
