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
    private static let maxPendingChunks = 64 // ~6.4s of 16kHz mono PCM16 (~100ms iOS tap frames)

    private struct State {
        var socket: GatewayWebSocketTask?
        var socketGen: UInt64 = 0
        var isOpen = false
        var pendingChunks: [Data] = []
        var lastMeterUptime: TimeInterval = 0
        var pendingMeterLevel: CGFloat = 0
        var sessionStartUptime: TimeInterval = 0
        var firstChunkUptime: TimeInterval = 0
        var lastChunkUptime: TimeInterval = 0
        var capturedChunks: Int = 0
        var sentChunks: Int = 0
        var droppedOverflowChunks: Int = 0
        var convertErrors: Int = 0
        var sendErrors: Int = 0
        var audioInterruptions: Int = 0
        var routeChanges: Int = 0
        var configChanges: Int = 0
        var converterRebuilds: Int = 0
        var lastEvent: String = ""
    }

    private let lock = OSAllocatedUnfairLock(initialState: State())

    func prepareForNewSession() {
        let now = ProcessInfo.processInfo.systemUptime
        lock.withLock { st in
            st.socket = nil
            st.socketGen = 0
            st.isOpen = false
            st.pendingChunks.removeAll(keepingCapacity: true)
            st.lastMeterUptime = 0
            st.pendingMeterLevel = 0
            st.sessionStartUptime = now
            st.firstChunkUptime = 0
            st.lastChunkUptime = 0
            st.capturedChunks = 0
            st.sentChunks = 0
            st.droppedOverflowChunks = 0
            st.convertErrors = 0
            st.sendErrors = 0
            st.audioInterruptions = 0
            st.routeChanges = 0
            st.configChanges = 0
            st.converterRebuilds = 0
            st.lastEvent = ""
        }
    }

    func recordConvertError() {
        lock.withLock { st in
            st.convertErrors += 1
            st.lastEvent = "convert_error"
        }
    }

    func recordSendError() {
        lock.withLock { st in
            st.sendErrors += 1
            st.lastEvent = "send_error"
        }
    }

    func recordRuntimeEvent(
        _ name: String,
        interruption: Bool = false,
        routeChange: Bool = false,
        configChange: Bool = false,
        rebuild: Bool = false
    ) {
        lock.withLock { st in
            if interruption { st.audioInterruptions += 1 }
            if routeChange { st.routeChanges += 1 }
            if configChange { st.configChanges += 1 }
            if rebuild { st.converterRebuilds += 1 }
            st.lastEvent = name
        }
    }

    func endPayloadJSON() -> String {
        let now = ProcessInfo.processInfo.systemUptime
        let telemetry: [String: Any] = lock.withLock { st in
            let firstMs = st.firstChunkUptime > 0 ? Int((st.firstChunkUptime - st.sessionStartUptime) * 1000) : -1
            let lastMs = st.lastChunkUptime > 0 ? Int((st.lastChunkUptime - st.sessionStartUptime) * 1000) : -1
            let lastGapMs = st.lastChunkUptime > 0 ? Int((now - st.lastChunkUptime) * 1000) : -1
            return [
                "capturedChunks": st.capturedChunks,
                "sentChunks": st.sentChunks,
                "droppedOverflow": st.droppedOverflowChunks,
                "convertErrs": st.convertErrors,
                "sendErrs": st.sendErrors,
                "firstChunkMs": firstMs,
                "lastChunkMs": lastMs,
                "lastChunkGapMs": lastGapMs,
                "interruptions": st.audioInterruptions,
                "routeChanges": st.routeChanges,
                "configChanges": st.configChanges,
                "converterRebuilds": st.converterRebuilds,
                "lastEvent": st.lastEvent
            ]
        }
        let payload: [String: Any] = [
            "type": "end",
            "telemetry": telemetry
        ]
        if let data = try? JSONSerialization.data(withJSONObject: payload),
           let json = String(data: data, encoding: .utf8) {
            return json
        }
        return "{\"type\":\"end\"}"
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

    func markOpenAndDrain(socketGen: UInt64) -> GatewayWebSocketTask? {
        while true {
            let batch: (GatewayWebSocketTask, [Data])? = lock.withLock { st in
                guard st.socketGen == socketGen, let ws = st.socket else { return nil }
                // Keep the tap buffering until the last batch has been submitted.
                let chunks = st.pendingChunks
                st.pendingChunks = []
                st.isOpen = chunks.isEmpty
                return (ws, chunks)
            }
            guard let (ws, chunks) = batch else { return nil }
            if chunks.isEmpty { return ws }
            for chunk in chunks {
                ws.send(.data(chunk)) { [weak self] err in
                    if err != nil {
                        self?.recordSendError()
                    }
                }
            }
            lock.withLock { st in
                st.sentChunks += chunks.count
            }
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
        let now = ProcessInfo.processInfo.systemUptime
        let target: GatewayWebSocketTask? = lock.withLock { st in
            st.capturedChunks += 1
            if st.firstChunkUptime == 0 {
                st.firstChunkUptime = now
            }
            st.lastChunkUptime = now
            if st.isOpen, let ws = st.socket {
                st.sentChunks += 1
                return ws
            }
            if st.pendingChunks.count >= Self.maxPendingChunks {
                st.pendingChunks.removeFirst()
                st.droppedOverflowChunks += 1
            }
            st.pendingChunks.append(data)
            return nil
        }
        target?.send(.data(data)) { [weak self] err in
            if err != nil {
                self?.recordSendError()
            }
        }
    }
}

public enum DictationTriggerSource: Equatable {
    case none
    case voiceButton
    case inputBox
    case inlineMic
    case alwaysMic
}

/// Dedicated serial background runtime for AVAudioSession and AVAudioEngine lifecycle.
/// Keeps CoreAudio hardware activation/teardown off MainActor so hold-to-talk UI transitions
/// and haptic feedback happen in 0ms without the 0.5-1.0s main-thread freeze.
private nonisolated final class DictationAudioRuntime: @unchecked Sendable {
    private struct LockState {
        var intendedGeneration: UInt64 = 0
        var hasEngine = false
    }

    private struct ActiveCaptureContext {
        let generation: UInt64
        let gate: DictationPCMGate
        let permissionDeniedError: String
        let routeUnavailableError: String
        let onMeterLevel: @Sendable (CGFloat) -> Void
        let onFailure: @Sendable (String) -> Void

        func resolvedMicUnavailableError() -> String {
            let isGranted = (AVAudioApplication.shared.recordPermission == .granted)
            switch AudioInputSessionPolicy.classifyUnavailableFailure(isPermissionGranted: isGranted) {
            case .permissionDenied:
                return permissionDeniedError
            case .routeOrHardwareUnavailable:
                return routeUnavailableError
            }
        }
    }

    private static let maxRebuildsPerSession = 3
    private static let minRebuildIntervalSeconds: TimeInterval = 0.4
    private static let logger = Logger(subsystem: "com.multigravity.app", category: "dictation")
    private let queue = DispatchQueue(label: "com.multigravity.dictation.audio", qos: .userInteractive)
    private let queueKey = DispatchSpecificKey<Void>()
    private let stateLock = OSAllocatedUnfairLock(initialState: LockState())
    private var audioEngine: AVAudioEngine?
    private var isSessionActive = false
    private var ownedSessionCategory: AudioInputSessionCategoryKind?
    private var ownedSessionMode: AudioInputSessionModeKind?
    private var didOverridePreferredInput = false
    private var activeContext: ActiveCaptureContext?
    private var activeHWFormatSignature: String = ""
    private var rebuildCount = 0
    private var lastRebuildUptime: TimeInterval = 0
    private var observers: [NSObjectProtocol] = []

    init() {
        queue.setSpecific(key: queueKey, value: ())
        registerAudioObservers()
    }

    deinit {
        for token in observers {
            NotificationCenter.default.removeObserver(token)
        }
        observers.removeAll()
    }

    private func registerAudioObservers() {
        let center = NotificationCenter.default
        let configToken = center.addObserver(
            forName: .AVAudioEngineConfigurationChange,
            object: nil,
            queue: nil
        ) { [weak self] note in
            let changedObject = note.object as AnyObject?
            self?.queue.async { [weak self] in
                guard let self, let ctx = self.activeContext, self.isIntended(ctx.generation),
                      let engine = self.audioEngine else { return }
                if let changedObject, changedObject !== engine { return }
                Self.logger.warning("AVAudioEngine configuration changed during dictation")
                ctx.gate.recordRuntimeEvent("config_change", configChange: true)
                self.attemptRecoveryOnQueue(reason: "config_change")
            }
        }
        observers.append(configToken)

        #if canImport(UIKit)
        let interruptionToken = center.addObserver(
            forName: AVAudioSession.interruptionNotification,
            object: AVAudioSession.sharedInstance(),
            queue: nil
        ) { [weak self] note in
            let rawType = note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
            self?.queue.async { [weak self] in
                guard let self, let ctx = self.activeContext, self.isIntended(ctx.generation) else { return }
                guard let rawType, let type = AVAudioSession.InterruptionType(rawValue: rawType) else { return }
                switch type {
                case .began:
                    Self.logger.warning("AVAudioSession interruption began during dictation")
                    ctx.gate.recordRuntimeEvent("interruption_began", interruption: true)
                case .ended:
                    Self.logger.info("AVAudioSession interruption ended during dictation; recovering")
                    ctx.gate.recordRuntimeEvent("interruption_ended")
                    self.attemptRecoveryOnQueue(reason: "interruption_ended")
                @unknown default:
                    break
                }
            }
        }
        observers.append(interruptionToken)

        let routeToken = center.addObserver(
            forName: AVAudioSession.routeChangeNotification,
            object: AVAudioSession.sharedInstance(),
            queue: nil
        ) { [weak self] note in
            let rawReason = note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt
            self?.queue.async { [weak self] in
                guard let self, let ctx = self.activeContext, self.isIntended(ctx.generation),
                      let engine = self.audioEngine else { return }
                let reason = rawReason.flatMap(AVAudioSession.RouteChangeReason.init(rawValue:))
                if reason == .categoryChange { return }
                let label = "route_change_\(rawReason ?? 0)"
                Self.logger.warning("AVAudioSession route changed during dictation: \(label, privacy: .public)")
                ctx.gate.recordRuntimeEvent(label, routeChange: true)
                let engineRunning = engine.isRunning
                let resolved = engine.inputNode.resolvedTapFormat(
                    voiceProcessingEnabled: false,
                    allowSettleRetry: false
                )
                let currentSig = resolved.format.map(Self.formatSignature) ?? ""
                if !engineRunning || (!currentSig.isEmpty && currentSig != self.activeHWFormatSignature) {
                    self.attemptRecoveryOnQueue(reason: label)
                }
            }
        }
        observers.append(routeToken)
        #endif
    }

    private static func formatSignature(_ fmt: AVAudioFormat) -> String {
        "\(Int(fmt.sampleRate))x\(fmt.channelCount)x\(fmt.commonFormat.rawValue)"
    }

    var hasActiveEngine: Bool {
        stateLock.withLock { $0.hasEngine }
    }

    private func isIntended(_ generation: UInt64) -> Bool {
        stateLock.withLock { $0.intendedGeneration == generation }
    }

    func startCapture(
        generation: UInt64,
        gate: DictationPCMGate,
        permissionDeniedError: String,
        routeUnavailableError: String,
        onMeterLevel: @escaping @Sendable (CGFloat) -> Void,
        onFailure: @escaping @Sendable (String) -> Void
    ) {
        stateLock.withLock { st in
            st.intendedGeneration = generation
        }

        let ctx = ActiveCaptureContext(
            generation: generation,
            gate: gate,
            permissionDeniedError: permissionDeniedError,
            routeUnavailableError: routeUnavailableError,
            onMeterLevel: onMeterLevel,
            onFailure: onFailure
        )

        queue.async { [weak self] in
            guard let self else { return }
            guard self.isIntended(generation) else { return }

            self.activeContext = ctx
            self.rebuildCount = 0
            self.lastRebuildUptime = 0

            if !self.activateAndBuildEngineOnQueue(ctx: ctx) {
                self.activeContext = nil
            }
        }
    }

    private func attemptRecoveryOnQueue(reason: String) {
        guard let ctx = activeContext, isIntended(ctx.generation) else { return }
        let now = ProcessInfo.processInfo.systemUptime
        guard rebuildCount < Self.maxRebuildsPerSession else {
            Self.logger.error("Dictation audio recovery exhausted after \(self.rebuildCount) attempts (\(reason, privacy: .public))")
            ctx.gate.recordRuntimeEvent("recovery_exhausted")
            teardownEngineOnQueue()
            activeContext = nil
            ctx.onFailure(String(localized: "麦克风中断未能恢复，请重新按住说话"))
            return
        }
        guard now - lastRebuildUptime >= Self.minRebuildIntervalSeconds else { return }
        rebuildCount += 1
        lastRebuildUptime = now
        ctx.gate.recordRuntimeEvent("rebuild_\(reason)", rebuild: true)
        if !activateAndBuildEngineOnQueue(ctx: ctx) {
            activeContext = nil
        }
    }

    /// Configures `AVAudioSession`, settles the hardware input route with bounded retries, and
    /// steps down `AudioInputSessionPolicy.dictationProfiles` if `.measurement` or Bluetooth HFP
    /// yields `0 Hz / 0 ch` on iPadOS 18+ or stalled external accessories.
    @discardableResult
    private func activateAndBuildEngineOnQueue(ctx: ActiveCaptureContext) -> Bool {
        teardownEngineOnQueue()

        guard let targetFormat = AVAudioFormat(
            commonFormat: .pcmFormatInt16,
            sampleRate: 16000,
            channels: 1,
            interleaved: true
        ) else {
            deactivateSessionIfOwnedOnQueue()
            if isIntended(ctx.generation) {
                ctx.onFailure(String(localized: "不支持 16kHz PCM 音频格式"))
            }
            return false
        }

        let session = AVAudioSession.sharedInstance()
        var lastSessionError: Error?
        var lastEngineStartError: Error?
        var lastConverterInitFailed = false
        var lastDiagSummary = ""

        for (profileIdx, profile) in AudioInputSessionPolicy.dictationProfiles.enumerated() {
            guard isIntended(ctx.generation) else {
                deactivateSessionIfOwnedOnQueue()
                return false
            }

            if profileIdx > 0 {
                Self.logger.warning("Dictation falling back to audio profile[\(profileIdx)]: \(profile.label, privacy: .public) (prev: \(lastDiagSummary, privacy: .public))")
                ctx.gate.recordRuntimeEvent("fallback_\(profile.label)")
            }

            do {
                try session.setCategory(
                    profile.category.avCategory,
                    mode: profile.mode.avMode,
                    options: profile.avCategoryOptions
                )
                if profile.preferBuiltInMic {
                    if session.applyPreferredBuiltInMicIfNeeded(forceBuiltIn: true) {
                        didOverridePreferredInput = true
                    }
                } else if didOverridePreferredInput {
                    didOverridePreferredInput = false
                    try? session.setPreferredInput(nil)
                }
                try session.setActive(true)
                isSessionActive = true
                ownedSessionCategory = profile.category
                ownedSessionMode = profile.mode
            } catch {
                lastSessionError = error
                lastDiagSummary = "setCategory/setActive failed: \(error.localizedDescription)"
                Self.logger.warning("Dictation session setup failed on \(profile.label, privacy: .public): \(error.localizedDescription, privacy: .public)")
                continue
            }

            // Up to 2 checks per profile: immediate (0ms on working devices) + 1 bounded settle retry.
            for attempt in 0..<2 {
                guard isIntended(ctx.generation) else {
                    deactivateSessionIfOwnedOnQueue()
                    return false
                }

                let engine = AVAudioEngine()
                let inputNode = engine.inputNode
                let probe = inputNode.resolvedTapFormat(
                    voiceProcessingEnabled: false,
                    allowSettleRetry: attempt == 0
                )
                lastDiagSummary = session.audioInputDiagnosticSummary(
                    outputFormat: probe.outputFormat,
                    inputFormat: probe.inputFormat
                )

                guard let hwFormat = probe.format else {
                    if attempt == 0 {
                        if !profile.preferBuiltInMic,
                           session.applyPreferredBuiltInMicIfNeeded(forceBuiltIn: false) {
                            didOverridePreferredInput = true
                        }
                        Self.logger.info("Dictation input format unsettled on \(profile.label, privacy: .public) (attempt 0, \(lastDiagSummary, privacy: .public)); retrying in \(profile.settleDelayMs)ms")
                        Thread.sleep(forTimeInterval: Double(profile.settleDelayMs) / 1000.0)
                        continue
                    }
                    break
                }

                guard let initialConverter = MonoPCM16Converter(from: hwFormat, to: targetFormat) else {
                    lastConverterInitFailed = true
                    Self.logger.warning("Dictation converter init failed on \(profile.label, privacy: .public): \(lastDiagSummary, privacy: .public)")
                    break
                }

                let gate = ctx.gate
                let generation = ctx.generation
                let onMeterLevel = ctx.onMeterLevel
                let converter = initialConverter
                var consecutiveConvertErrors = 0
                var rebuildDispatched = false

                inputNode.installTap(onBus: 0, bufferSize: 2048, format: hwFormat) { [weak self] buffer, _ in
                    let result = converter.convert(buffer: buffer)
                    guard result.status != .error, result.error == nil,
                          let outBuf = result.buffer, outBuf.frameLength > 0,
                          let ch = outBuf.int16ChannelData?[0] else {
                        consecutiveConvertErrors += 1
                        gate.recordConvertError()
                        Self.logger.warning("Dictation PCM convert failed (status=\(result.status.rawValue), streak=\(consecutiveConvertErrors))")
                        if !converter.rebuild(for: buffer.format) {
                            converter.reset()
                        }
                        if consecutiveConvertErrors >= 3 && !rebuildDispatched {
                            rebuildDispatched = true
                            self?.queue.async { [weak self] in
                                guard let self, self.isIntended(generation) else { return }
                                self.attemptRecoveryOnQueue(reason: "convert_errors")
                            }
                        }
                        return
                    }
                    consecutiveConvertErrors = 0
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

                guard isIntended(ctx.generation) else {
                    inputNode.removeTap(onBus: 0)
                    deactivateSessionIfOwnedOnQueue()
                    return false
                }

                do {
                    engine.prepare()
                    try engine.start()
                    audioEngine = engine
                    activeHWFormatSignature = Self.formatSignature(hwFormat)
                    stateLock.withLock { $0.hasEngine = true }
                    if profileIdx > 0 || attempt > 0 {
                        Self.logger.info("Dictation audio started via \(profile.label, privacy: .public) (attempt=\(attempt), \(lastDiagSummary, privacy: .public))")
                    }
                    return true
                } catch {
                    inputNode.removeTap(onBus: 0)
                    engine.stop()
                    lastEngineStartError = error
                    Self.logger.warning("Dictation engine.start failed on \(profile.label, privacy: .public): \(error.localizedDescription, privacy: .public) (\(lastDiagSummary, privacy: .public))")
                    break
                }
            }
        }

        Self.logger.error("Dictation audio exhausted all fallback profiles: \(lastDiagSummary, privacy: .public)")
        let hadActivatedSession = isSessionActive || ownedSessionCategory != nil
        deactivateSessionIfOwnedOnQueue()
        if isIntended(ctx.generation) {
            if let engineErr = lastEngineStartError {
                ctx.onFailure(String(localized: "启动麦克风失败: \(engineErr.localizedDescription)"))
            } else if lastConverterInitFailed {
                ctx.onFailure(String(localized: "音频采样率转换初始化失败"))
            } else if !hadActivatedSession, let sessErr = lastSessionError {
                ctx.onFailure(String(localized: "无法配置音频会话: \(sessErr.localizedDescription)"))
            } else {
                ctx.onFailure(ctx.resolvedMicUnavailableError())
            }
        }
        return false
    }

    func stopCapture(deactivateImmediately: Bool = true) {
        _ = deactivateImmediately
        stateLock.withLock { st in
            st.intendedGeneration = 0
            st.hasEngine = false
        }
        // Always release the owned audio session asynchronously off MainActor right after
        // teardown so background transitions, VoiceCallManager, AudioRecorderManager, and TTS are
        // never interrupted by a stale delayed deactivation timer.
        queue.async { [weak self] in
            guard let self else { return }
            self.activeContext = nil
            self.activeHWFormatSignature = ""
            self.teardownEngineOnQueue()
            self.deactivateSessionIfOwnedOnQueue()
        }
    }

    func stopForDeinit() {
        stateLock.withLock { st in
            st.intendedGeneration = 0
            st.hasEngine = false
        }
        // Strongly capture `self` for this single cleanup closure so all queue-owned fields
        // (`activeContext`, `activeHWFormatSignature`, `audioEngine`, `isSessionActive`) and
        // AVAudioEngine/AVAudioSession teardown execute strictly on `queue` with zero data race.
        queue.async {
            self.activeContext = nil
            self.activeHWFormatSignature = ""
            self.teardownEngineOnQueue()
            self.deactivateSessionIfOwnedOnQueue()
        }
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
        let session = AVAudioSession.sharedInstance()
        let shouldDeactivate = isSessionActive && AudioInputSessionPolicy.shouldDeactivateOwnedSession(
            ownedCategory: ownedSessionCategory,
            ownedMode: ownedSessionMode,
            currentCategory: session.category.policyKind,
            currentMode: session.mode.policyKind
        )
        isSessionActive = false
        ownedSessionCategory = nil
        ownedSessionMode = nil
        if didOverridePreferredInput {
            didOverridePreferredInput = false
            try? session.setPreferredInput(nil)
        }
        // Only deactivate if no other module (VoiceCall uses .voiceChat, TTS uses .playback) took over.
        if shouldDeactivate {
            try? session.setActive(false, options: .notifyOthersOnDeactivation)
        }
    }
}

public nonisolated struct DictationFlushResult: Sendable {
    public let text: String
    public let recognizedNewSpeech: Bool
    public let failed: Bool
    public let completedCleanly: Bool
    public let userEditedManually: Bool

    public init(
        text: String,
        recognizedNewSpeech: Bool,
        failed: Bool,
        completedCleanly: Bool = false,
        userEditedManually: Bool = false
    ) {
        self.text = text
        self.recognizedNewSpeech = recognizedNewSpeech
        self.failed = failed
        self.completedCleanly = completedCleanly
        self.userEditedManually = userEditedManually
    }

    /// 仅当本轮收到服务端 `complete` 定稿信号、全程未发生断线重连、用户未手动接管编辑、未报错且确有新语音文本时才允许自动发送；
    /// 断线、超时、主动中止或用户已改稿仍保留草稿，但严禁自动发送半截指令。
    public var canAutoSend: Bool {
        !failed
            && completedCleanly
            && !userEditedManually
            && recognizedNewSpeech
            && !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }
}

/// 原生流式语音听写管理器 (/gateway/audio/dictate)
@MainActor
@Observable
public final class AudioDictationManager {
    public private(set) var isDictating = false
    public private(set) var isFinalizing = false
    public private(set) var soundLevels: [CGFloat] = Array(repeating: idleSoundLevel, count: waveformBarCount)
    public private(set) var sessionInitialText: String = ""
    public private(set) var liveCommittedText: String = ""
    public private(set) var liveInterimText: String = ""
    public var triggerSource: DictationTriggerSource = .none
    public var isHoldToTalkActive = false
    public var isCancellingHold = false
    public var isHoldLocked = false
    public var holdDragOffsetX: CGFloat = 0
    public var holdDragOffsetY: CGFloat = 0
    public var isAutoSendingHoldResult = false

    public var isAlwaysMicCardActive: Bool {
        triggerSource == .alwaysMic && (isDictating || isAutoSendingHoldResult || (isHoldLocked && isFinalizing))
    }

    public func lockHoldDictation() {
        guard isDictating else { return }
        isHoldLocked = true
        isHoldToTalkActive = false
        isCancellingHold = false
        holdDragOffsetX = 0
        holdDragOffsetY = 0
    }

    public var hasLivePreviewText: Bool {
        !liveCommittedText.isEmpty || !liveInterimText.isEmpty
    }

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
    private var failedInSession = false
    private var receivedServerComplete = false
    private var hadTransportDisconnectInSession = false
    private var readCurrentText: (() -> String)?
    private var lastWrittenText: String?
    private var userEditedManuallyInSession = false
    @ObservationIgnored private nonisolated(unsafe) var finalizeWaiters: [CheckedContinuation<DictationFlushResult, Never>] = []
    private var onTranscriptUpdate: ((String) -> Void)?
    private var onError: ((String) -> Void)?
    @ObservationIgnored private nonisolated(unsafe) var backgroundObserver: NSObjectProtocol?

    // 句段多句累加与末尾标点状态机（含跨轮原标点记忆与续说自动补标点）
    private var transcriptAssembler = DictationTranscriptAssembler()

    public var didReceiveTranscriptInSession: Bool {
        transcriptAssembler.recognizedNewSpeech
    }

    private var keepTrailingPunctuation: Bool {
        AIAssistManager.shared.prefs.dictationTrailingPunctuation
    }

    public var currentMergedText: String {
        transcriptAssembler.currentDisplayText(keepTrailingPunctuation: keepTrailingPunctuation)
    }

    private func syncLivePreviewState(clear: Bool = false) {
        if clear {
            if !liveCommittedText.isEmpty { liveCommittedText = "" }
            if !liveInterimText.isEmpty { liveInterimText = "" }
            return
        }
        let parts = transcriptAssembler.livePreviewParts(keepTrailingPunctuation: keepTrailingPunctuation)
        if liveCommittedText != parts.committed {
            liveCommittedText = parts.committed
        }
        if liveInterimText != parts.interim {
            liveInterimText = parts.interim
        }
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
            waiter.resume(returning: DictationFlushResult(text: "", recognizedNewSpeech: false, failed: true))
        }
        finalizeWaiters.removeAll()
    }

    public func start(
        cascadeId: String,
        baseURL: URL,
        initialText: String = "",
        triggerSource: DictationTriggerSource = .voiceButton,
        isHoldToTalk: Bool = false,
        startLocked: Bool = false,
        readCurrentText: (() -> String)? = nil,
        onTranscriptUpdate: @escaping (String) -> Void,
        onError: @escaping (String) -> Void
    ) {
        if isDictating { return }
        if isReceiving || isFinalizing || webSocketTask != nil || reconnectTask != nil {
            cleanupWebSocket(expectedGeneration: sessionGeneration)
        }
        sessionGeneration &+= 1
        let activeGen = sessionGeneration

        let effectiveInitialText = readCurrentText?() ?? initialText
        transcriptAssembler.beginSession(initialText: effectiveInitialText)
        self.sessionInitialText = effectiveInitialText
        syncLivePreviewState(clear: true)
        self.activeCascadeId = cascadeId
        self.activeBaseURL = baseURL
        self.reconnectAttempts = 0
        self.authRejectedInAttempt = false
        self.relayUnavailableInAttempt = false
        self.failedInSession = false
        self.receivedServerComplete = false
        self.hadTransportDisconnectInSession = false
        self.readCurrentText = readCurrentText
        self.lastWrittenText = effectiveInitialText
        self.userEditedManuallyInSession = false

        self.onTranscriptUpdate = onTranscriptUpdate
        self.onError = onError

        pcmGate.prepareForNewSession()
        self.soundLevels = Array(repeating: Self.idleSoundLevel, count: Self.waveformBarCount)
        self.triggerSource = triggerSource
        self.isHoldToTalkActive = !startLocked && isHoldToTalk
        self.isCancellingHold = false
        self.isHoldLocked = startLocked
        self.holdDragOffsetX = 0
        self.holdDragOffsetY = 0
        self.isAutoSendingHoldResult = false
        self.isDictating = true
        self.isFinalizing = false
        self.isReceiving = true

        // Launch CoreAudio capture on the dedicated userInteractive serial queue immediately,
        // and defer WebSocket + Keychain/E2EE request setup to the next MainActor turn so the
        // touch-down visual & haptic frame commits with zero synchronous I/O.
        let permissionDeniedMsg = Self.localizedMicUnavailableError()
        let routeUnavailableMsg = Self.localizedMicRouteUnavailableError()
        audioRuntime.startCapture(
            generation: activeGen,
            gate: pcmGate,
            permissionDeniedError: permissionDeniedMsg,
            routeUnavailableError: routeUnavailableMsg,
            onMeterLevel: { [weak self] level in
                Task { @MainActor [weak self] in
                    self?.pushSoundLevel(level, expectedGeneration: activeGen)
                }
            },
            onFailure: { [weak self] message in
                Task { @MainActor [weak self] in
                    guard let self, self.sessionGeneration == activeGen else { return }
                    self.onError?(message)
                    self.cleanupWebSocket(expectedGeneration: activeGen, failed: true)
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
            cleanupWebSocket(expectedGeneration: sessionGen, failed: true)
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
        guard let ws = pcmGate.markOpenAndDrain(socketGen: socketGen) else { return }
        // If the user already tapped stop before the socket finished opening, flush buffered PCM
        // and send the end signal now so short dictations still finalize cleanly.
        if isFinalizing && !isDictating {
            ws.send(.string(pcmGate.endPayloadJSON())) { _ in }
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

        if !authRejectedInAttempt && reconnectAttempts < Self.maxReconnectAttempts {
            reconnectAttempts += 1
            hadTransportDisconnectInSession = true
            if let committed = transcriptAssembler.commitPendingInterim(keepTrailingPunctuation: keepTrailingPunctuation) {
                syncLivePreviewState()
                emitTranscriptUpdate(committed)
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
        cleanupWebSocket(expectedGeneration: sessionGen, failed: true)
    }

    /// 取消本次听写并丢弃本次识别文本，将输入框回滚至听写前的原始草稿。
    public func cancel() {
        let restoreText = transcriptAssembler.cancelSession()
        sessionInitialText = ""
        syncLivePreviewState(clear: true)
        let callback = onTranscriptUpdate
        failedInSession = false
        receivedServerComplete = false
        hadTransportDisconnectInSession = false
        userEditedManuallyInSession = false
        lastWrittenText = nil
        readCurrentText = nil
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
        isHoldLocked = false
        holdDragOffsetX = 0
        holdDragOffsetY = 0
        isAutoSendingHoldResult = false
        pcmGate.markDisconnected(keepPending: false)
        webSocketTask?.cancel()
        webSocketTask = nil
        callback?(restoreText)
        if !finalizeWaiters.isEmpty {
            let waiters = finalizeWaiters
            finalizeWaiters.removeAll()
            for waiter in waiters {
                waiter.resume(returning: DictationFlushResult(text: restoreText, recognizedNewSpeech: false, failed: false, completedCleanly: false))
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
                ws.send(.string(pcmGate.endPayloadJSON())) { [weak self] _ in
                    // 保留接收窗口（绑定代际号），等待上游或自定义 OpenAI 兼容 STT 返回最终识别结果及 complete 标志
                    DispatchQueue.main.asyncAfter(deadline: .now() + 15.0) { [weak self] in
                        self?.cleanupWebSocket(expectedGeneration: gen)
                    }
                }
            } else {
                // Socket still handshaking: give it a window to open, flush buffered speech and end.
                DispatchQueue.main.asyncAfter(deadline: .now() + 15.0) { [weak self] in
                    self?.cleanupWebSocket(expectedGeneration: gen)
                }
            }
        } else {
            cleanupWebSocket(expectedGeneration: gen)
        }
    }

    /// 停止听写并等待最终识别片段定稿后再返回，防止点击发送时丢失末尾 1-2 个词或事后倒灌输入框。
    public func stopAndFlush(timeoutSeconds: Double = 15.0) async -> String {
        await stopAndFlushResult(timeoutSeconds: timeoutSeconds).text
    }

    private func hasUserEditedTarget() -> Bool {
        if userEditedManuallyInSession {
            return true
        }
        guard let readCurrentText, let expected = lastWrittenText else {
            return false
        }
        if readCurrentText() != expected {
            userEditedManuallyInSession = true
            return true
        }
        return false
    }

    private func emitTranscriptUpdate(_ fullText: String) {
        guard !hasUserEditedTarget() else { return }
        lastWrittenText = fullText
        onTranscriptUpdate?(fullText)
    }

    private var flushResult: DictationFlushResult {
        let editedManually = hasUserEditedTarget()
        return DictationFlushResult(
            text: currentMergedText,
            recognizedNewSpeech: transcriptAssembler.recognizedNewSpeech,
            failed: failedInSession,
            completedCleanly: receivedServerComplete && !hadTransportDisconnectInSession && !editedManually,
            userEditedManually: editedManually
        )
    }

    public func stopAndFlushResult(timeoutSeconds: Double = 12.0) async -> DictationFlushResult {
        if !isDictating && !isReceiving && !isFinalizing && !audioRuntime.hasActiveEngine && webSocketTask == nil && reconnectTask == nil {
            return flushResult
        }
        let gen = sessionGeneration
        if hasUserEditedTarget() {
            cleanupWebSocket(expectedGeneration: gen)
            return flushResult
        }
        if isDictating || audioRuntime.hasActiveEngine {
            stop()
        }
        if !isReceiving && !isFinalizing {
            return flushResult
        }
        if Task.isCancelled {
            cleanupWebSocket(expectedGeneration: gen)
            return flushResult
        }
        return await withTaskCancellationHandler {
            await withCheckedContinuation { continuation in
                if Task.isCancelled || (!isReceiving && !isFinalizing) {
                    cleanupWebSocket(expectedGeneration: gen)
                    continuation.resume(returning: flushResult)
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
        holdDragOffsetX = 0
        holdDragOffsetY = 0
        soundLevels = Array(repeating: Self.idleSoundLevel, count: Self.waveformBarCount)
        audioRuntime.stopCapture(deactivateImmediately: deactivateImmediately)
    }

    private func cleanupWebSocket(expectedGeneration: UInt64, failed: Bool = false) {
        guard expectedGeneration == sessionGeneration else { return }
        if failed {
            failedInSession = true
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
        isHoldLocked = false
        holdDragOffsetX = 0
        holdDragOffsetY = 0
        isAutoSendingHoldResult = false
        socketGeneration &+= 1
        pcmGate.markDisconnected(keepPending: false)
        webSocketTask?.cancel()
        webSocketTask = nil

        // 若连接关闭时仍有尚未定稿的临时文本，自动提交定稿（用户已手动编辑草稿时绝不覆写）
        if hadActive, let committed = transcriptAssembler.commitPendingInterim(keepTrailingPunctuation: keepTrailingPunctuation) {
            emitTranscriptUpdate(committed)
        }
        sessionInitialText = ""
        syncLivePreviewState(clear: true)
        if !finalizeWaiters.isEmpty {
            let waiters = finalizeWaiters
            finalizeWaiters.removeAll()
            let finalOutput = flushResult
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
            onError?(err)
            cleanupWebSocket(expectedGeneration: gen, failed: true)
            return
        }
        if let type = obj["type"] as? String, type == "complete" {
            receivedServerComplete = true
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
            let keepTail = keepTrailingPunctuation
            if isReplace {
                // 整段口语精修定稿：保留听写前已有草稿，整体替换本次听写内容（防止重复拼接）
                if let updated = transcriptAssembler.applyReplace(resolved, keepTrailingPunctuation: keepTail) {
                    syncLivePreviewState()
                    emitTranscriptUpdate(updated)
                }
            } else if isFinal {
                // 当前句子已定稿：提交并按末尾标点策略输出
                if let updated = transcriptAssembler.applyFinal(resolved, keepTrailingPunctuation: keepTail) {
                    syncLivePreviewState()
                    emitTranscriptUpdate(updated)
                }
            } else {
                // 当前句子正在流式识别中：拼在已定稿文本后面实时预览
                if let updated = transcriptAssembler.applyInterim(resolved, keepTrailingPunctuation: keepTail) {
                    syncLivePreviewState()
                    emitTranscriptUpdate(updated)
                }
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

    private static func localizedMicRouteUnavailableError() -> String {
        switch AppUILanguage.current {
        case .zhHans: return "当前未检测到可用麦克风输入，请检查蓝牙或外接音频设备后重试"
        case .zhHant: return "目前未偵測到可用麥克風輸入，請檢查藍牙或外接音訊裝置後重試"
        case .ja: return "利用可能なマイク入力が検出されませんでした。Bluetooth や外部オーディオ機器を確認して再試行してください"
        case .tr: return "Kullanılabilir mikrofon girişi algılanmadı. Bluetooth veya harici ses cihazını kontrol edip tekrar deneyin"
        case .vi: return "Không phát hiện đầu vào micro khả dụng. Hãy kiểm tra thiết bị Bluetooth hoặc âm thanh ngoài rồi thử lại"
        case .ko: return "사용 가능한 마이크 입력이 감지되지 않았습니다. 블루투스나 외부 오디오 기기를 확인한 뒤 다시 시도해 주세요"
        case .ptBR: return "Nenhuma entrada de microfone disponível foi detectada. Verifique dispositivos Bluetooth ou de áudio externo e tente novamente"
        case .ru: return "Доступный микрофонный вход не обнаружен. Проверьте Bluetooth или внешние аудиоустройства и повторите попытку"
        case .es: return "No se detectó una entrada de micrófono disponible. Comprueba tus dispositivos Bluetooth o de audio externo y reintenta"
        case .de: return "Kein verfügbarer Mikrofoneingang erkannt. Prüfe Bluetooth- oder externe Audiogeräte und versuche es erneut"
        case .fr: return "Aucune entrée microphone disponible détectée. Vérifiez vos périphériques Bluetooth ou audio externes puis réessayez"
        case .id: return "Input mikrofon yang tersedia tidak terdeteksi. Periksa perangkat Bluetooth atau audio eksternal lalu coba lagi"
        case .th: return "ไม่พบอินพุตไมโครโฟนที่ใช้งานได้ กรุณาตรวจสอบอุปกรณ์ Bluetooth หรืออุปกรณ์เสียงภายนอกแล้วลองอีกครั้ง"
        case .it: return "Nessun ingresso microfono disponibile rilevato. Controlla i dispositivi Bluetooth o audio esterni e riprova"
        case .pl: return "Nie wykryto dostępnego wejścia mikrofonu. Sprawdź urządzenia Bluetooth lub zewnętrzne audio i spróbuj ponownie"
        case .ar: return "لم يتم اكتشاف مدخل ميكروفون متاح. تحقق من أجهزة Bluetooth أو الصوت الخارجية ثم حاول مجددًا"
        case .uk: return "Доступний мікрофонний вхід не виявлено. Перевірте Bluetooth або зовнішні аудіопристрої та спробуйте ще раз"
        case .he: return "לא זוהתה כניסת מיקרופון זמינה. בדוק התקני Bluetooth או שמע חיצוניים ונסה שוב"
        case .ms: return "Tiada input mikrofon yang tersedia dikesan. Semak peranti Bluetooth atau audio luaran dan cuba lagi"
        case .en: return "No active microphone input detected. Check Bluetooth or external audio accessories and try again."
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
        Self.sessionEpochLock.withLock { $0 &+= 1 }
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

    private nonisolated static let sessionDeactivationQueue = DispatchQueue(
        label: "com.multigravity.narration.session",
        qos: .utility
    )
    private nonisolated static let sessionEpochLock = OSAllocatedUnfairLock<UInt64>(initialState: 0)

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
            let gen = Self.sessionEpochLock.withLock { state -> UInt64 in
                state &+= 1
                return state
            }
            Self.sessionDeactivationQueue.async {
                guard Self.sessionEpochLock.withLock({ $0 == gen }) else { return }
                let session = AVAudioSession.sharedInstance()
                if session.category == .playback && session.mode == .spokenAudio {
                    try? session.setActive(false, options: .notifyOthersOnDeactivation)
                }
            }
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
