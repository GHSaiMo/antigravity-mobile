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
