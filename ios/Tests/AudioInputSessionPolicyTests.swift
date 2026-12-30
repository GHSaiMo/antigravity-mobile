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

        // 9. VoicePlaybackBufferState coalesces initial jitter chunks and does NOT re-buffer on brief mid-sentence drains.
        do {
            var state = VoicePlaybackBufferState()
            assertTrue(state.isJitterBuffering, "starts in jitter pre-buffering mode")

            let c1 = Data(repeating: 0x11, count: 3600)
            let c2 = Data(repeating: 0x22, count: 3600)
            assertEq(state.enqueue(c1, engineReady: true), .bufferedNeedsTimer, "sub-threshold chunk waits for jitter timer")
            assertTrue(state.isJitterBuffering)

            let flushDecision = state.enqueue(c2, engineReady: true)
            assertEq(flushDecision, .flushNow(c1 + c2), "reaching minJitterBytes coalesces and flushes immediately")
            assertTrue(!state.isJitterBuffering)
            assertEq(state.bufferedBytes, 0)

            state.markBufferScheduled()
            assertEq(state.pendingBuffers, 1)

            // Buffer drains briefly mid-sentence: must trigger idle decay timer WITHOUT immediately re-arming jitter buffer.
            let shouldStartDecay = state.markBufferPlayedBack()
            assertTrue(shouldStartDecay, "draining to 0 starts idle decay timer")
            assertTrue(!state.isJitterBuffering, "brief mid-sentence drain must NOT immediately re-arm jitter pre-buffering")

            // Next chunk arrives before idle decay expires -> schedules directly with 0ms jitter stall!
            let c3 = Data(repeating: 0x33, count: 1600)
            assertEq(state.enqueue(c3, engineReady: true), .scheduleDirectly(c3))
            state.markBufferScheduled()
            assertTrue(!state.completeIdleDecay(), "stale idle decay must be ignored while new buffer is pending")
            assertTrue(!state.isJitterBuffering)

            // End of utterance: buffer finishes and full idle decay window completes -> re-arms jitter pre-buffering.
            assertTrue(state.markBufferPlayedBack())
            assertTrue(state.completeIdleDecay())
            assertTrue(state.isJitterBuffering, "genuine turn pause re-arms jitter pre-buffering for next utterance")
        }

        // 10. VoicePlaybackBufferState preserves bounded audio during engine detach/setup instead of dropping chunks.
        do {
            var state = VoicePlaybackBufferState()
            let pre = Data(repeating: 0x44, count: 2400)
            assertEq(state.enqueue(pre, engineReady: false), .buffered, "buffers audio while engine is initializing")
            assertEq(state.flushOnTimeout(engineReady: false, isSettingUpEngine: true), nil)
            assertTrue(state.hasBufferedAudio, "keeps buffered audio while engine setup is in flight")

            // Detaching mid-call for route rebuild preserves buffered chunks while resetting pending count.
            state.markBufferScheduled()
            state.markEngineDetached()
            assertEq(state.pendingBuffers, 0)
            assertTrue(state.isJitterBuffering)
            assertTrue(state.hasBufferedAudio)

            // Once engine becomes ready, timeout flush delivers buffered audio intact.
            assertEq(state.flushOnTimeout(engineReady: true, isSettingUpEngine: false), pre)
            assertTrue(!state.isJitterBuffering)
            assertTrue(!state.hasBufferedAudio)

            // Overflow cap trims oldest chunks while engine is unavailable.
            for i in 0..<20 {
                _ = state.enqueue(Data(repeating: UInt8(i), count: 16_000), engineReady: false)
            }
            assertTrue(state.bufferedBytes <= VoicePlaybackBufferState.maxPrestartBufferedBytes, "prestart buffer stays bounded")
        }

        // 11. Explicit reset (barge-in / clear_audio) discards queued chunks and re-arms jitter buffering immediately.
        do {
            var state = VoicePlaybackBufferState()
            _ = state.enqueue(Data(repeating: 0x55, count: 8000), engineReady: true)
            state.markBufferScheduled()
            state.reset()
            assertTrue(state.isJitterBuffering)
            assertEq(state.pendingBuffers, 0)
            assertEq(state.bufferedBytes, 0)
        }

        // 12. VoiceBackgroundRecoveryPolicy preserves brief auto-resume on background socket drops and repairs paused/stale audio on foreground return.
        do {
            assertTrue(VoiceBackgroundRecoveryPolicy.shouldSuspendForBackgroundResume(isInCall: true, isAppInBackground: true, hasActiveBaseURL: true))
            assertTrue(!VoiceBackgroundRecoveryPolicy.shouldSuspendForBackgroundResume(isInCall: true, isAppInBackground: false, hasActiveBaseURL: true))
            assertTrue(!VoiceBackgroundRecoveryPolicy.shouldSuspendForBackgroundResume(isInCall: false, isAppInBackground: true, hasActiveBaseURL: true))
            assertTrue(!VoiceBackgroundRecoveryPolicy.shouldSuspendForBackgroundResume(isInCall: true, isAppInBackground: true, hasActiveBaseURL: false))

            assertEq(
                VoiceBackgroundRecoveryPolicy.foregroundAudioAction(
                    engineRunning: true,
                    playerPlaying: true,
                    isSettingUpEngine: false,
                    needsRecovery: false,
                    needsForceRebuild: false
                ),
                .none
            )
            assertEq(
                VoiceBackgroundRecoveryPolicy.foregroundAudioAction(
                    engineRunning: true,
                    playerPlaying: false,
                    isSettingUpEngine: false,
                    needsRecovery: false,
                    needsForceRebuild: false
                ),
                .recover,
                "paused playerNode after background interruption must recover even if engine.isRunning is true"
            )
            assertEq(
                VoiceBackgroundRecoveryPolicy.foregroundAudioAction(
                    engineRunning: true,
                    playerPlaying: true,
                    isSettingUpEngine: false,
                    needsRecovery: true,
                    needsForceRebuild: true
                ),
                .forceRebuild,
                "background route or engine configuration change must trigger forceRebuild on foreground return"
            )
            assertEq(
                VoiceBackgroundRecoveryPolicy.foregroundAudioAction(
                    engineRunning: false,
                    playerPlaying: false,
                    isSettingUpEngine: true,
                    needsRecovery: true,
                    needsForceRebuild: false
                ),
                .none,
                "in-flight engine setup is not interrupted unless a forceRebuild was queued"
            )
            assertEq(
                VoiceBackgroundRecoveryPolicy.foregroundAudioAction(
                    engineRunning: false,
                    playerPlaying: false,
                    isSettingUpEngine: true,
                    needsRecovery: true,
                    needsForceRebuild: true
                ),
                .forceRebuild
            )

            assertTrue(VoiceBackgroundRecoveryPolicy.shouldAutoResumeAfterBackgroundSuspend(elapsedSeconds: 0))
            assertTrue(VoiceBackgroundRecoveryPolicy.shouldAutoResumeAfterBackgroundSuspend(elapsedSeconds: 45))
            assertTrue(!VoiceBackgroundRecoveryPolicy.shouldAutoResumeAfterBackgroundSuspend(elapsedSeconds: 45.1))
            assertTrue(!VoiceBackgroundRecoveryPolicy.shouldAutoResumeAfterBackgroundSuspend(elapsedSeconds: -1))
            assertTrue(!VoiceBackgroundRecoveryPolicy.shouldAutoResumeAfterBackgroundSuspend(elapsedSeconds: .nan))
        }

        // Recorder (.playAndRecord + .default) ownership deactivation guard: never tear down VoiceCall, Dictation, or Playback.
        do {
            assertTrue(
                AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                    ownedCategory: .playAndRecord,
                    ownedMode: .default,
                    currentCategory: .playAndRecord,
                    currentMode: .default
                ),
                "recorder should deactivate when session is still playAndRecord/default"
            )
            assertTrue(
                !AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                    ownedCategory: .playAndRecord,
                    ownedMode: .default,
                    currentCategory: .playAndRecord,
                    currentMode: .voiceChat
                ),
                "recorder deactivation must never tear down an active VoiceCall (.voiceChat) session"
            )
            assertTrue(
                !AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                    ownedCategory: .playAndRecord,
                    ownedMode: .default,
                    currentCategory: .playAndRecord,
                    currentMode: .measurement
                ),
                "recorder deactivation must never tear down an active Dictation (.measurement) session"
            )
            assertTrue(
                !AudioInputSessionPolicy.shouldDeactivateOwnedSession(
                    ownedCategory: .playAndRecord,
                    ownedMode: .default,
                    currentCategory: nil,
                    currentMode: nil
                ),
                "recorder deactivation must not deactivate an unowned playback/ambient session"
            )
        }

        print("AudioInputSessionPolicyTests: ALL PASSED")
    }
}
