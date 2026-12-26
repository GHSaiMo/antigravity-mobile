import Foundation

/// Pure Foundation-only mirror of AVAudioSession / AVAudioEngine input selection decisions so
/// iPadOS 18+ route-settle retry, `.measurement`/Bluetooth fallback ladders, and session ownership
/// checks remain decoupled from UIKit/AVFAudio and unit-testable via standalone `swiftc`.
public nonisolated enum AudioInputSessionCategoryKind: String, Equatable, Sendable {
    case playAndRecord
    case record
}

public nonisolated enum AudioInputSessionModeKind: String, Equatable, Sendable {
    case measurement
    case voiceChat
    case `default`
}

public nonisolated struct AudioInputSessionProfile: Equatable, Sendable {
    public let category: AudioInputSessionCategoryKind
    public let mode: AudioInputSessionModeKind
    public let allowDefaultToSpeaker: Bool
    public let allowBluetoothHFP: Bool
    public let allowBluetoothA2DP: Bool
    public let preferBuiltInMic: Bool
    public let settleDelayMs: Int
    public let label: String

    public init(
        category: AudioInputSessionCategoryKind,
        mode: AudioInputSessionModeKind,
        allowDefaultToSpeaker: Bool,
        allowBluetoothHFP: Bool,
        allowBluetoothA2DP: Bool,
        preferBuiltInMic: Bool,
        settleDelayMs: Int,
        label: String
    ) {
        self.category = category
        self.mode = mode
        self.allowDefaultToSpeaker = allowDefaultToSpeaker
        self.allowBluetoothHFP = allowBluetoothHFP
        self.allowBluetoothA2DP = allowBluetoothA2DP
        self.preferBuiltInMic = preferBuiltInMic
        self.settleDelayMs = settleDelayMs
        self.label = label
    }
}

public nonisolated struct AudioInputFormatCandidate: Equatable, Sendable {
    public let sampleRate: Double
    public let channelCount: UInt32

    public init(sampleRate: Double, channelCount: UInt32) {
        self.sampleRate = sampleRate
        self.channelCount = channelCount
    }

    public var isValid: Bool {
        sampleRate.isFinite && sampleRate > 0 && channelCount > 0
    }
}

public nonisolated enum AudioInputFormatResolution: Equatable, Sendable {
    case useOutputBus
    case useInputBus
    case needsSettleRetry
    case unavailable
}

public nonisolated struct AudioInputPortSnapshot: Equatable, Sendable {
    public static let builtInMicPortType = "MicrophoneBuiltIn"

    public let uid: String
    public let portType: String
    public let portName: String

    public init(uid: String, portType: String, portName: String) {
        self.uid = uid
        self.portType = portType
        self.portName = portName
    }

    public var isBuiltInMic: Bool {
        portType == Self.builtInMicPortType
    }
}

public nonisolated enum AudioInputFailureKind: Equatable, Sendable {
    case permissionDenied
    case routeOrHardwareUnavailable
}

public nonisolated enum AudioInputSessionPolicy {
    /// Ordered fallback ladder for streaming dictation (`AudioDictationManager`).
    /// Profile 0 preserves exact zero-latency primary behavior on working devices; subsequent
    /// profiles only execute when `AVAudioSession` activation or hardware input format fails
    /// (e.g. iPadOS 18 `.measurement` / Bluetooth HFP / external accessory routing stalls).
    public static let dictationProfiles: [AudioInputSessionProfile] = [
        AudioInputSessionProfile(
            category: .playAndRecord,
            mode: .measurement,
            allowDefaultToSpeaker: true,
            allowBluetoothHFP: true,
            allowBluetoothA2DP: false,
            preferBuiltInMic: false,
            settleDelayMs: 80,
            label: "playAndRecord/measurement/btHFP"
        ),
        AudioInputSessionProfile(
            category: .playAndRecord,
            mode: .default,
            allowDefaultToSpeaker: true,
            allowBluetoothHFP: true,
            allowBluetoothA2DP: false,
            preferBuiltInMic: false,
            settleDelayMs: 60,
            label: "playAndRecord/default/btHFP"
        ),
        AudioInputSessionProfile(
            category: .playAndRecord,
            mode: .default,
            allowDefaultToSpeaker: true,
            allowBluetoothHFP: false,
            allowBluetoothA2DP: false,
            preferBuiltInMic: true,
            settleDelayMs: 60,
            label: "playAndRecord/default/builtIn"
        ),
        AudioInputSessionProfile(
            category: .record,
            mode: .default,
            allowDefaultToSpeaker: false,
            allowBluetoothHFP: false,
            allowBluetoothA2DP: false,
            preferBuiltInMic: true,
            settleDelayMs: 80,
            label: "record/default/builtIn"
        )
    ]

    /// Ordered fallback ladder for full-duplex Gemini Live voice calls (`VoiceCallManager`).
    /// Keeps `.playAndRecord` + `.voiceChat` first for hardware AEC; falls back to dropping
    /// Bluetooth options / forcing built-in mic, then `.default` mode only if `.voiceChat`
    /// fails to expose a valid input format.
    public static let voiceCallProfiles: [AudioInputSessionProfile] = [
        AudioInputSessionProfile(
            category: .playAndRecord,
            mode: .voiceChat,
            allowDefaultToSpeaker: true,
            allowBluetoothHFP: true,
            allowBluetoothA2DP: true,
            preferBuiltInMic: false,
            settleDelayMs: 80,
            label: "playAndRecord/voiceChat/bt"
        ),
        AudioInputSessionProfile(
            category: .playAndRecord,
            mode: .voiceChat,
            allowDefaultToSpeaker: true,
            allowBluetoothHFP: false,
            allowBluetoothA2DP: false,
            preferBuiltInMic: true,
            settleDelayMs: 80,
            label: "playAndRecord/voiceChat/builtIn"
        ),
        AudioInputSessionProfile(
            category: .playAndRecord,
            mode: .default,
            allowDefaultToSpeaker: true,
            allowBluetoothHFP: false,
            allowBluetoothA2DP: false,
            preferBuiltInMic: true,
            settleDelayMs: 80,
            label: "playAndRecord/default/builtIn"
        )
    ]

    /// Selects a safe tap format for `AVAudioInputNode` without risking CoreAudio's uncatchable
    /// `IsFormatSampleRateAndChannelCountValid` / `format.sampleRate == hwFormat.sampleRate`
    /// assertions during mid-flight route transitions.
    public static func selectTapFormat(
        output: AudioInputFormatCandidate,
        input: AudioInputFormatCandidate,
        voiceProcessingEnabled: Bool,
        allowSettleRetry: Bool
    ) -> AudioInputFormatResolution {
        if voiceProcessingEnabled {
            if output.isValid { return .useOutputBus }
            if input.isValid { return .useInputBus }
            return .unavailable
        }

        if output.isValid && input.isValid {
            if abs(output.sampleRate - input.sampleRate) < 1.0 {
                return .useOutputBus
            }
            return allowSettleRetry ? .needsSettleRetry : .useInputBus
        }
        if output.isValid {
            return .useOutputBus
        }
        if input.isValid {
            return .useInputBus
        }
        return .unavailable
    }

    /// Returns the built-in microphone port UID when a route has no active inputs or when the
    /// active fallback profile explicitly requests escaping a stalled external/Bluetooth route.
    public static func preferredBuiltInMicUID(
        currentRouteInputs: [AudioInputPortSnapshot],
        availableInputs: [AudioInputPortSnapshot],
        forceBuiltIn: Bool
    ) -> String? {
        guard forceBuiltIn || currentRouteInputs.isEmpty else { return nil }
        return availableInputs.first(where: \.isBuiltInMic)?.uid
    }

    /// Distinguishes genuine microphone permission denial from hardware/route unavailability so
    /// users who already granted permission are never misled into re-checking Settings.
    public static func classifyUnavailableFailure(isPermissionGranted: Bool) -> AudioInputFailureKind {
        isPermissionGranted ? .routeOrHardwareUnavailable : .permissionDenied
    }

    /// Only deactivate the shared `AVAudioSession` if the currently active category and mode still
    /// match what this owner activated, avoiding disrupting another audio owner (e.g. VoiceCall,
    /// Narration TTS, or video playback).
    public static func shouldDeactivateOwnedSession(
        ownedCategory: AudioInputSessionCategoryKind?,
        ownedMode: AudioInputSessionModeKind?,
        currentCategory: AudioInputSessionCategoryKind?,
        currentMode: AudioInputSessionModeKind?
    ) -> Bool {
        guard let ownedCategory, let ownedMode,
              let currentCategory, let currentMode else {
            return false
        }
        return ownedCategory == currentCategory && ownedMode == currentMode
    }
}

/// Pure Foundation state machine governing iOS real-time voice downlink jitter buffering.
/// Keeps `isJitterBuffering == false` across brief mid-sentence buffer drains so short
/// inter-clause pauses or 20–250ms network jitter never inject artificial 120ms re-buffering
/// dropouts, and only re-arms pre-buffering after a genuine silence window or explicit clear.
public nonisolated struct VoicePlaybackBufferState: Equatable, Sendable {
    public static let minJitterBytes: Int = 7200                // ~150ms @ 24kHz 16-bit mono
    public static let maxPrestartBufferedBytes: Int = 128_000   // ~2.67s cap while engine boots/rebuilds
    public static let trimmedPrestartTargetBytes: Int = 64_000
    public static let jitterTimeoutNs: UInt64 = 120_000_000     // 120ms max initial pre-buffer wait
    public static let idleRebufferDelayNs: UInt64 = 350_000_000 // 350ms silence before re-arming jitter buffer

    public enum EnqueueDecision: Equatable, Sendable {
        case buffered
        case bufferedNeedsTimer
        case flushNow(Data)
        case scheduleDirectly(Data)
    }

    public private(set) var isJitterBuffering: Bool = true
    public private(set) var pendingBuffers: Int = 0
    public private(set) var bufferedChunks: [Data] = []
    public private(set) var bufferedBytes: Int = 0

    public init() {}

    public var hasBufferedAudio: Bool {
        !bufferedChunks.isEmpty
    }

    public mutating func reset() {
        bufferedChunks.removeAll()
        bufferedBytes = 0
        pendingBuffers = 0
        isJitterBuffering = true
    }

    /// Called when the audio engine detaches for a route change / rebuild: resets in-flight
    /// scheduled count and re-arms jitter buffering while preserving bounded pre-buffered chunks.
    public mutating func markEngineDetached() {
        pendingBuffers = 0
        isJitterBuffering = true
        trimBufferedIfNeeded()
    }

    public mutating func enqueue(_ pcmData: Data, engineReady: Bool) -> EnqueueDecision {
        guard !pcmData.isEmpty else { return .buffered }

        if !engineReady {
            isJitterBuffering = true
            bufferedChunks.append(pcmData)
            bufferedBytes += pcmData.count
            trimBufferedIfNeeded()
            return .buffered
        }

        if isJitterBuffering {
            bufferedChunks.append(pcmData)
            bufferedBytes += pcmData.count
            if bufferedBytes >= Self.minJitterBytes {
                isJitterBuffering = false
                return .flushNow(takeMergedBufferedData())
            }
            return .bufferedNeedsTimer
        }

        return .scheduleDirectly(pcmData)
    }

    public mutating func flushOnTimeout(engineReady: Bool, isSettingUpEngine: Bool) -> Data? {
        guard engineReady else {
            if !isSettingUpEngine {
                isJitterBuffering = false
                bufferedChunks.removeAll()
                bufferedBytes = 0
            } else {
                isJitterBuffering = true
                trimBufferedIfNeeded()
            }
            return nil
        }

        isJitterBuffering = false
        guard !bufferedChunks.isEmpty else { return nil }
        return takeMergedBufferedData()
    }

    public mutating func markBufferScheduled() {
        pendingBuffers += 1
    }

    /// Invoked when a scheduled buffer completes playback (`.dataPlayedBack`).
    /// Does NOT immediately re-arm `isJitterBuffering`; returns `true` when playback has drained
    /// and the caller should start the idle decay timer (`idleRebufferDelayNs`).
    public mutating func markBufferPlayedBack() -> Bool {
        pendingBuffers = max(0, pendingBuffers - 1)
        return pendingBuffers == 0 && bufferedChunks.isEmpty
    }

    /// Invoked when the idle decay timer finishes without new audio arriving.
    /// Re-arms `isJitterBuffering` for the next utterance and returns `true` if still idle.
    public mutating func completeIdleDecay() -> Bool {
        guard pendingBuffers == 0 && bufferedChunks.isEmpty else {
            return false
        }
        isJitterBuffering = true
        return true
    }

    private mutating func trimBufferedIfNeeded() {
        guard bufferedBytes > Self.maxPrestartBufferedBytes else { return }
        while bufferedBytes > Self.trimmedPrestartTargetBytes, !bufferedChunks.isEmpty {
            bufferedBytes -= bufferedChunks.removeFirst().count
        }
    }

    private mutating func takeMergedBufferedData() -> Data {
        defer {
            bufferedChunks.removeAll()
            bufferedBytes = 0
        }
        if bufferedChunks.count == 1, let only = bufferedChunks.first {
            return only
        }
        var merged = Data()
        merged.reserveCapacity(bufferedBytes)
        for chunk in bufferedChunks {
            merged.append(chunk)
        }
        return merged
    }
}

/// Pure Foundation policy governing iOS voice-call background grace recovery when running
/// without `UIBackgroundModes: audio` (zero extra App Store background-audio review friction).
public nonisolated enum VoiceBackgroundRecoveryPolicy {
    public static let defaultAutoResumeWindowSeconds: TimeInterval = 45

    public enum ForegroundAudioAction: Equatable, Sendable {
        case none
        case recover
        case forceRebuild
    }

    /// When iOS suspends or tears down an active socket while the app is backgrounded/locked
    /// (often milliseconds before the `beginBackgroundTask` expiration handler fires), preserve
    /// a brief auto-resume snapshot instead of surfacing a spurious disconnect failure.
    public static func shouldSuspendForBackgroundResume(
        isInCall: Bool,
        isAppInBackground: Bool,
        hasActiveBaseURL: Bool
    ) -> Bool {
        isInCall && isAppInBackground && hasActiveBaseURL
    }

    /// Determines whether returning to the foreground within the grace window must resume a
    /// paused player node or rebuild the audio engine after background route/config changes.
    public static func foregroundAudioAction(
        engineRunning: Bool,
        playerPlaying: Bool,
        isSettingUpEngine: Bool,
        needsRecovery: Bool,
        needsForceRebuild: Bool
    ) -> ForegroundAudioAction {
        if needsForceRebuild {
            return .forceRebuild
        }
        if isSettingUpEngine {
            return .none
        }
        if needsRecovery || !engineRunning || !playerPlaying {
            return .recover
        }
        return .none
    }

    public static func shouldAutoResumeAfterBackgroundSuspend(
        elapsedSeconds: TimeInterval,
        maxResumeWindowSeconds: TimeInterval = defaultAutoResumeWindowSeconds
    ) -> Bool {
        elapsedSeconds.isFinite && elapsedSeconds >= 0 && elapsedSeconds <= maxResumeWindowSeconds
    }
}
