// From the repo root:
// swiftc -parse-as-library ios/Multigravity/Services/AudioInputSessionPolicy.swift ios/Tests/AudioInputSessionPolicyTests.swift -o /tmp/audio-input-session-policy-tests && /tmp/audio-input-session-policy-tests

import Foundation

private func assertEq<T: Equatable>(_ actual: T, _ expected: T, _ msg: String = "", line: Int = #line) {
    if actual != expected {
        fputs("FAIL line \(line): \(msg)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ msg: String = "", line: Int = #line) {
    if !cond {
        fputs("FAIL line \(line): \(msg)\n", stderr)
        exit(1)
    }
}

@main
enum AudioInputSessionPolicyTests {
    static func main() {
        // 1. Dictation fallback ladder starts with low-latency measurement+btHFP and steps down to pure record+builtIn.
        do {
            let profiles = AudioInputSessionPolicy.dictationProfiles
            assertEq(profiles.count, 4, "dictation fallback ladder has 4 profiles")
            assertEq(profiles[0].category, .playAndRecord)
            assertEq(profiles[0].mode, .measurement)
            assertTrue(profiles[0].allowBluetoothHFP)
            assertTrue(!profiles[0].preferBuiltInMic)

            assertEq(profiles[1].category, .playAndRecord)
            assertEq(profiles[1].mode, .default)
            assertTrue(profiles[1].allowBluetoothHFP)

            assertEq(profiles[2].category, .playAndRecord)
            assertEq(profiles[2].mode, .default)
            assertTrue(!profiles[2].allowBluetoothHFP)
            assertTrue(profiles[2].preferBuiltInMic)

            assertEq(profiles[3].category, .record)
            assertEq(profiles[3].mode, .default)
            assertTrue(!profiles[3].allowDefaultToSpeaker)
            assertTrue(!profiles[3].allowBluetoothHFP)
            assertTrue(profiles[3].preferBuiltInMic)
        }

        // 2. VoiceCall fallback ladder preserves AEC (.voiceChat) first, then drops BT / forces built-in, then .default.
        do {
            let profiles = AudioInputSessionPolicy.voiceCallProfiles
            assertEq(profiles.count, 3, "voiceCall fallback ladder has 3 profiles")
            assertEq(profiles[0].category, .playAndRecord)
            assertEq(profiles[0].mode, .voiceChat)
            assertTrue(profiles[0].allowBluetoothHFP && profiles[0].allowBluetoothA2DP)

            assertEq(profiles[1].category, .playAndRecord)
            assertEq(profiles[1].mode, .voiceChat)
            assertTrue(!profiles[1].allowBluetoothHFP && !profiles[1].allowBluetoothA2DP)
            assertTrue(profiles[1].preferBuiltInMic)

            assertEq(profiles[2].category, .playAndRecord)
            assertEq(profiles[2].mode, .default)
            assertTrue(profiles[2].preferBuiltInMic)
        }

        // 3. Format candidate validation rejects 0, negative, NaN, and Inf sample rates or 0 channels.
        do {
            assertTrue(AudioInputFormatCandidate(sampleRate: 48000, channelCount: 1).isValid)
            assertTrue(AudioInputFormatCandidate(sampleRate: 44100, channelCount: 4).isValid)
            assertTrue(!AudioInputFormatCandidate(sampleRate: 0, channelCount: 1).isValid)
            assertTrue(!AudioInputFormatCandidate(sampleRate: 48000, channelCount: 0).isValid)
            assertTrue(!AudioInputFormatCandidate(sampleRate: -16000, channelCount: 1).isValid)
            assertTrue(!AudioInputFormatCandidate(sampleRate: .nan, channelCount: 1).isValid)
            assertTrue(!AudioInputFormatCandidate(sampleRate: .infinity, channelCount: 1).isValid)
        }

        // 4. Tap format selection on non-VP input node (dictation).
        do {
            let valid48 = AudioInputFormatCandidate(sampleRate: 48000, channelCount: 1)
            let valid16 = AudioInputFormatCandidate(sampleRate: 16000, channelCount: 1)
            let zero = AudioInputFormatCandidate(sampleRate: 0, channelCount: 0)

            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: valid48, input: valid48, voiceProcessingEnabled: false, allowSettleRetry: true),
                .useOutputBus,
                "matching valid output/input selects output bus immediately"
            )
            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: zero, input: valid48, voiceProcessingEnabled: false, allowSettleRetry: true),
                .useInputBus,
                "zero outputFormat falls back to valid inputFormat"
            )
            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: valid48, input: zero, voiceProcessingEnabled: false, allowSettleRetry: true),
                .useOutputBus,
                "valid outputFormat with zero inputFormat selects output bus"
            )
            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: valid48, input: valid16, voiceProcessingEnabled: false, allowSettleRetry: true),
                .needsSettleRetry,
                "mismatched output/input sample rates trigger settle retry on attempt 0"
            )
            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: valid48, input: valid16, voiceProcessingEnabled: false, allowSettleRetry: false),
                .useInputBus,
                "persistent sample rate mismatch falls back to hardware inputFormat to satisfy CoreAudio assertion"
            )
            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: zero, input: zero, voiceProcessingEnabled: false, allowSettleRetry: true),
                .unavailable,
                "both zero formats report unavailable"
            )
        }

        // 5. Tap format selection on VoiceProcessingIO (VoiceCall) permits output/input rate differences.
        do {
            let vpOut = AudioInputFormatCandidate(sampleRate: 16000, channelCount: 1)
            let hwIn = AudioInputFormatCandidate(sampleRate: 48000, channelCount: 2)
            let zero = AudioInputFormatCandidate(sampleRate: 0, channelCount: 0)

            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: vpOut, input: hwIn, voiceProcessingEnabled: true, allowSettleRetry: true),
                .useOutputBus,
                "VP enabled prefers valid outputFormat even when raw inputFormat differs"
            )
            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: zero, input: hwIn, voiceProcessingEnabled: true, allowSettleRetry: true),
                .useInputBus,
                "VP enabled falls back to inputFormat when outputFormat is zero"
            )
            assertEq(
                AudioInputSessionPolicy.selectTapFormat(output: zero, input: zero, voiceProcessingEnabled: true, allowSettleRetry: true),
                .unavailable
            )
        }

        // 6. Preferred built-in mic selection triggers when route inputs are empty or fallback forces built-in.
        do {
            let builtIn = AudioInputPortSnapshot(uid: "BuiltInMic-1", portType: AudioInputPortSnapshot.builtInMicPortType, portName: "iPad Microphone")
            let bt = AudioInputPortSnapshot(uid: "BT-AirPods", portType: "BluetoothHFP", portName: "AirPods Pro")

            assertEq(
                AudioInputSessionPolicy.preferredBuiltInMicUID(currentRouteInputs: [bt], availableInputs: [builtIn, bt], forceBuiltIn: false),
                nil,
                "keeps active Bluetooth route when not forced"
            )
            assertEq(
                AudioInputSessionPolicy.preferredBuiltInMicUID(currentRouteInputs: [], availableInputs: [bt, builtIn], forceBuiltIn: false),
                "BuiltInMic-1",
                "selects built-in mic when current route has no inputs"
            )
            assertEq(
                AudioInputSessionPolicy.preferredBuiltInMicUID(currentRouteInputs: [bt], availableInputs: [bt, builtIn], forceBuiltIn: true),
                "BuiltInMic-1",
                "forces built-in mic when fallback profile escapes stalled BT route"
            )
            assertEq(
                AudioInputSessionPolicy.preferredBuiltInMicUID(currentRouteInputs: [], availableInputs: [bt], forceBuiltIn: true),
                nil,
                "returns nil cleanly when no built-in mic exists"
            )
        }

        // 7. Error classification separates granted-permission route failure from real permission denial.
        do {
            assertEq(AudioInputSessionPolicy.classifyUnavailableFailure(isPermissionGranted: true), .routeOrHardwareUnavailable)
            assertEq(AudioInputSessionPolicy.classifyUnavailableFailure(isPermissionGranted: false), .permissionDenied)
        }

        // 8. Session ownership deactivation guard prevents clobbering VoiceCall / TTS / Recorder sessions.
        do {
            assertTrue(AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                ownedCategory: .playAndRecord,
                ownedMode: .measurement,
                currentCategory: .playAndRecord,
                currentMode: .measurement
            ))
            assertTrue(AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                ownedCategory: .record,
                ownedMode: .default,
                currentCategory: .record,
                currentMode: .default
            ))
            assertTrue(!AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                ownedCategory: .playAndRecord,
                ownedMode: .measurement,
                currentCategory: .playAndRecord,
                currentMode: .voiceChat
            ), "must not deactivate VoiceCall takeover")
            assertTrue(!AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                ownedCategory: .playAndRecord,
                ownedMode: .default,
                currentCategory: nil,
                currentMode: nil
            ), "must not deactivate playback/ambient takeover")
            assertTrue(!AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                ownedCategory: nil,
                ownedMode: nil,
                currentCategory: .playAndRecord,
                currentMode: .default
            ), "must not deactivate unowned session")
        }

        print("AudioInputSessionPolicyTests: ALL PASSED")
    }
}
